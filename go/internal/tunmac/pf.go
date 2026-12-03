package tunmac

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

// The block of the kill switch on macOS is a set of rules of the packet
// filter pf, in an anchor of our own. doc.go says what pf can and cannot do
// for it; docs/TUN.md has the reasons.

const (
	// Anchor holds our rules and nothing else. Apple's main ruleset
	// (/etc/pf.conf) evaluates every anchor right below "com.apple" in the
	// order of their names, so this one comes before Apple's own (200.AirDrop,
	// 250.ApplicationFirewall) and needs no line of its own in the main
	// ruleset. Nothing of Apple's is changed.
	Anchor     = parent + "/" + anchorName
	parent     = "com.apple"
	anchorName = "000.TailSocks"

	// reference is the rule of the main ruleset that makes pf look into
	// Anchor, as "pfctl -s rules" prints it.
	reference = `anchor "com.apple/*"`

	// LastWay is what an administrator can still do when this program is
	// gone. It removes only our rules. pf itself may stay enabled until the
	// computer starts again, which blocks nothing.
	LastWay = "sudo pfctl -a '" + Anchor + "' -F all"

	// TunName is our tunnel. macOS lets a tunnel choose only its number, and
	// only root can make one. A fixed number lets the rules name it before
	// it exists and after a crash. The system gives out the lowest free
	// number, so another program gets this one only if it asks for it.
	TunName = "utun842"

	// BlockGID is the group that our tailscaled runs with, and no account
	// has it. pf cannot tell programs apart; it knows the user and the group
	// of the socket that a TCP or UDP packet comes from. Only root can start
	// a process with a group that it is not a member of, so a packet of
	// root's with this group is our tailscaled's, or that of another program
	// that root started this way on purpose.
	BlockGID = 842842

	pfctlTimeout = 10 * time.Second
	tokenFile    = "pf-token.json"
	labelPrefix  = "tailsocks-"
)

// ruleLines returns our rules, one rule per line and none with a list, so
// that pf keeps them one to one and their labels can be counted. Every rule
// ends the evaluation ("quick"), so no later rule of another program can let
// out what these block. None keeps state: a state would go on passing packets
// with the same addresses after the socket's owner has ended.
func ruleLines(tun string, gid int, lan bool) []string {
	rules := []string{
		"pass out quick on lo0 all",
		"pass out quick on " + tun + " all",
	}
	// No DNS past the tunnel, also not from tailscaled's own sockets, so
	// these come before the rule for its group. Its resolver at
	// 100.100.100.100 answers other programs. With an exit node and "allow
	// LAN access" it asks a server in the local network with a socket of its
	// own (tsdial.dialOneUser ends in SystemDial there), and that server asks
	// the internet for us. The router's DNS is closed by this too.
	//
	// tailscaled looks up the names that it needs itself, of control and the
	// relays, with getaddrinfo: mDNSResponder sends those questions, as
	// another user, so the rule for our group never let them out. With an
	// exit node mDNSResponder asks 100.100.100.100, through the tunnel. If
	// that has no answer, tailscaled has only what it saved earlier and the
	// relays' own lookup over HTTPS. docs/TUN.md says when that is enough.
	for _, port := range []int{53, 853} {
		for _, proto := range []string{"tcp", "udp"} {
			rules = append(rules, fmt.Sprintf("block drop out quick proto %s from any to any port %d", proto, port))
		}
	}
	// tailscaled gives a connection that is meant for the tunnel the tunnel's
	// address (patch 88), and the answers of what listens there have it too.
	// Such a packet that got this far leaves through another interface, so it
	// is blocked before the rule for the group could let it out. pf looks at
	// every packet, so this also holds when a route changes later. In
	// parentheses pf uses the addresses that the interface has at the time
	// (pf.conf(5)), and no others from tailscaled's range: an internet
	// provider may have given the Mac one. NOT CONFIRMED: that pfctl accepts
	// it before the interface exists.
	for _, family := range []string{"inet", "inet6"} {
		rules = append(rules, fmt.Sprintf("block drop out quick %s from (%s) to any", family, tun))
	}
	rules = append(rules,
		// Our tailscaled, see BlockGID. Its other packets, such as ICMP, have
		// no socket that pf can find and are blocked.
		fmt.Sprintf("pass out quick proto tcp all user 0 group %d", gid),
		fmt.Sprintf("pass out quick proto udp all user 0 group %d", gid),
		// DHCP, only as a broadcast and to the multicast address of the local
		// network. Since macOS 10.14 any user's program may bind a port below
		// 1024, so "from port 68" proves nothing here, unlike on Linux: with
		// "to any" it would be a way out to any server that listens on port
		// 67. A broadcast does not leave the local network. The renewal that
		// a client sends straight to its server is blocked by this; the
		// client then asks again by broadcast before the lease ends.
		"pass out quick inet proto udp from any port 68 to 255.255.255.255 port 67",
		"pass out quick inet6 proto udp from any port 546 to ff02::1:2 port 547",
	)
	// Neighbour discovery and multicast listeners. pf cannot ask for the hop
	// limit 255 that keeps such a packet in its own network, as the block on
	// Linux does, so any program may send these types anywhere.
	for _, kind := range []int{133, 134, 135, 136, 130, 131, 132, 143} {
		rules = append(rules, fmt.Sprintf("pass out quick inet6 proto ipv6-icmp all icmp6-type %d", kind))
	}
	if lan {
		// Its DNS is closed above.
		for _, net := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16"} {
			rules = append(rules, "pass out quick inet from any to "+net)
		}
		for _, net := range []string{"fc00::/7", "fe80::/10"} {
			rules = append(rules, "pass out quick inet6 from any to "+net)
		}
	}
	return append(rules, "block drop out quick all")
}

// ruleset is what is loaded into the anchor, and the labels that prove later
// that exactly this is still there.
type ruleset struct {
	text   string
	labels []string
}

func newRuleset(tun string, gid int, lan bool) ruleset {
	return newRulesetOf(ruleLines(tun, gid, lan), Anchor)
}

func newRulesetOf(lines []string, anchor string) ruleset {
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	id := hex.EncodeToString(sum[:4])
	var r ruleset
	var b strings.Builder
	b.WriteString("# TailSocks kill switch. To remove it: sudo pfctl -a '" + anchor + "' -F all\n")
	for n, line := range lines {
		label := fmt.Sprintf("%s%s-%d-of-%d", labelPrefix, id, n+1, len(lines))
		r.labels = append(r.labels, label)
		// A pass keeps no state unless it says so: the guard of TUN via hev
		// keeps it for the owner's TCP, see hevRuleLines.
		if strings.HasPrefix(line, "pass ") && !strings.HasSuffix(line, " keep state") {
			line += " no state"
		}
		fmt.Fprintf(&b, "%s label \"%s\"\n", line, label)
	}
	r.text = b.String()
	return r
}

var labelRE = regexp.MustCompile(`label "([^"]*)"`)

// matches reports whether what "pfctl -a Anchor -s rules" printed is exactly
// this ruleset: the same number of rules, each with its label, in order, and
// nothing else. The text of a rule is not compared, since pfctl prints it in
// its own words. So rules that root loads on purpose under our labels are not
// noticed; a flush, a reload and added or missing rules are.
func (r ruleset) matches(printed string) bool {
	n := 0
	for _, line := range strings.Split(printed, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		m := labelRE.FindStringSubmatch(line)
		if m == nil || n >= len(r.labels) || m[1] != r.labels[n] {
			return false
		}
		n++
	}
	return n == len(r.labels)
}

// BlockState is what pf has now.
type BlockState struct {
	Enabled    bool // pf filters at all
	Referenced bool // the main ruleset looks into Anchor
	Rules      bool // Anchor has exactly our rules
	LAN        bool // and they are the ones that let the local network out
	Empty      bool // Anchor has no rules at all
	// Before lists what pf looks at before our rules: rules of the main
	// ruleset, other programs' anchors below "com.apple" whose names sort
	// before ours, and "set skip on" for an interface, where pf uses no rules
	// at all. One of them may let out what ours would block.
	Before []string
}

// On reports whether the block is complete and nothing is known that may
// open it.
func (s BlockState) On() bool { return s.InPlace() && len(s.Before) == 0 }

// InPlace reports whether pf uses exactly our rules. Rules of another program
// may still come first, see Shadowed.
func (s BlockState) InPlace() bool { return s.Enabled && s.Referenced && s.Rules }

// Shadowed returns an error that lists Before, or nil. Any rule or anchor that
// can decide about a packet before ours may let it out. Which of them do is
// not guessed: with one of them the block is not known to hold. We do not
// read the rules inside another program's anchor, and we remove nothing.
func (s BlockState) Shadowed() error {
	if len(s.Before) == 0 {
		return nil
	}
	return fmt.Errorf("%d rule(s), anchor(s) or setting(s) of %w come before ours in pf and may let traffic out that ours would block, so it is not known whether the block holds: %.400s",
		len(s.Before), tunservice.ErrOtherProgram, strings.Join(s.Before, "; "))
}

// Runner runs /sbin/pfctl. The real one is in host_darwin.go.
type Runner interface {
	PFCtl(ctx context.Context, stdin string, args ...string) (stdout, stderr string, err error)
}

// PF is the block. It never loads, flushes or changes the main ruleset or
// another program's anchor, and never disables pf: it loads and flushes
// Anchor, and takes and releases one "enable reference" of pf.
type PF struct {
	run  Runner
	dir  string                 // the service's folder, for the token
	boot func() (string, error) // names this run of the computer
	tun  string
	gid  int

	// The anchor's name below "com.apple", the token's file and the rules.
	// TUN via hev has its own, see hev.go, so that neither mode's block can
	// take the other's away.
	name  string
	token string
	lines func(lan bool) []string
	// own are anchors of this program that pf reads before ours. pf keeps
	// listing an anchor after its rules are gone, so one of them counts as
	// coming first only while it has rules: TUN via hev must not refuse
	// because native TUN once ran (found in mac-tun, 02.12).
	own []string
}

func NewPF(run Runner, dir string, boot func() (string, error)) *PF {
	p := &PF{run: run, dir: dir, boot: boot, tun: TunName, gid: BlockGID, name: anchorName, token: tokenFile}
	p.lines = func(lan bool) []string { return ruleLines(p.tun, p.gid, lan) }
	return p
}

func (p *PF) anchor() string { return parent + "/" + p.name }

func (p *PF) ruleset(lan bool) ruleset { return newRulesetOf(p.lines(lan), p.anchor()) }

func (p *PF) pfctl(stdin string, args ...string) (stdout, stderr string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), pfctlTimeout)
	defer cancel()
	stdout, stderr, err = p.run.PFCtl(ctx, stdin, args...)
	if err != nil {
		err = fmt.Errorf("pfctl %s: %w: %.300q", strings.Join(args, " "), err, lastLine(stderr))
	}
	return stdout, stderr, err
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	return s[strings.LastIndexByte(s, '\n')+1:]
}

// State only reads.
func (p *PF) State() (st BlockState, err error) {
	info, _, err := p.pfctl("", "-s", "info")
	if err != nil {
		return st, err
	}
	enabled, ok := parseInfo(info)
	if !ok {
		return st, fmt.Errorf("pfctl -s info does not say whether pf is enabled: %.100q", info)
	}
	main, _, err := p.pfctl("", "-s", "rules")
	if err != nil {
		return st, err
	}
	ours, err := p.ours()
	if err != nil {
		return st, err
	}
	st.Enabled = enabled
	st.Referenced, st.Before = parseMain(main)
	st.Empty = strings.TrimSpace(ours) == ""
	// Only the names of the anchors right below "com.apple" (pfctl(8)), not
	// their rules. pf goes through them in the order of their bytes.
	names, stderr, err := p.pfctl("", "-a", parent, "-s", "Anchors")
	if err != nil && !anchorMissing(stderr) {
		return st, err
	}
	first, listed := anchorsBefore(names, p.name)
	if !listed && !st.Empty {
		return st, fmt.Errorf("pfctl does not list our anchor though it has rules, so it is not known which ones come before it: %.200q", names)
	}
	if first, err = p.dropEmptyOwn(first); err != nil {
		return st, err
	}
	if st.Referenced {
		st.Before = append(st.Before, first...)
	}
	interfaces, _, err := p.pfctl("", "-v", "-s", "Interfaces")
	if err != nil {
		return st, err
	}
	skipped, ok := parseSkipped(interfaces, p.tun)
	if !ok {
		return st, errors.New("pfctl lists no interfaces, so it is not known which ones pf skips")
	}
	st.Before = append(st.Before, skipped...)
	switch {
	case p.ruleset(false).matches(ours):
		st.Rules = true
	case p.ruleset(true).matches(ours):
		st.Rules, st.LAN = true, true
	}
	return st, nil
}

// dropEmptyOwn leaves out of before those of our own anchors that have no
// rules. An error means it is not known.
func (p *PF) dropEmptyOwn(before []string) ([]string, error) {
	for _, name := range p.own {
		line := fmt.Sprintf("anchor %q", parent+"/"+name)
		i := slices.Index(before, line)
		if i < 0 {
			continue
		}
		out, stderr, err := p.pfctl("", "-a", parent+"/"+name, "-s", "rules")
		if err != nil && !anchorMissing(stderr) {
			return before, err
		}
		if err != nil || strings.TrimSpace(out) == "" {
			before = slices.Delete(slices.Clone(before), i, i+1)
		}
	}
	return before, nil
}

// ours returns the rules in our anchor as pfctl prints them. pf forgets an
// anchor that has no rules, and pfctl then fails instead of printing nothing.
func (p *PF) ours() (string, error) {
	out, stderr, err := p.pfctl("", "-a", p.anchor(), "-s", "rules")
	if err != nil && anchorMissing(stderr) {
		return "", nil
	}
	return out, err
}

// anchorMissing reports whether pfctl failed because the anchor is not there.
// The texts are OpenBSD's and Apple's as remembered, NOT CHECKED on macOS:
// if they are wrong, a missing anchor counts as "not known", which is the
// safe side, and docs/TUN-TESTS.md has the step that shows the real text.
func anchorMissing(stderr string) bool {
	s := strings.ToLower(stderr)
	return strings.Contains(s, "diocgetrules") || strings.Contains(s, "does not exist") || strings.Contains(s, "not found")
}

// parseInfo reads the first line of "pfctl -s info".
func parseInfo(out string) (enabled, ok bool) {
	for _, line := range strings.Split(out, "\n") {
		if status, is := strings.CutPrefix(strings.TrimSpace(line), "Status:"); is {
			status = strings.TrimSpace(status)
			return strings.HasPrefix(status, "Enabled"), strings.HasPrefix(status, "Enabled") || strings.HasPrefix(status, "Disabled")
		}
	}
	return false, false
}

// parseMain reads "pfctl -s rules" of the main ruleset: whether it looks into
// our anchor, and which of its rules come before that and can decide about a
// packet. Rules that only change packets, such as "scrub-anchor", cannot.
func parseMain(out string) (referenced bool, before []string) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, reference):
			return true, before
		case strings.HasPrefix(line, "pass"), strings.HasPrefix(line, "block"), strings.HasPrefix(line, "anchor"), strings.HasPrefix(line, "match"):
			before = append(before, line)
		}
	}
	return false, nil
}

// anchorsBefore reads "pfctl -a com.apple -s Anchors", one anchor in a line,
// with or without its path. It returns those that pf goes through before
// ours, and whether ours is in the list.
func anchorsBefore(out, anchorName string) (before []string, listed bool) {
	for _, line := range strings.Split(out, "\n") {
		name := strings.TrimPrefix(strings.TrimSpace(line), parent+"/")
		switch {
		case name == "":
		case name == anchorName:
			listed = true
		case name < anchorName:
			before = append(before, fmt.Sprintf("anchor %q", parent+"/"+name))
		}
	}
	return before, listed
}

// parseSkipped reads "pfctl -v -s Interfaces", one interface or group in a
// line, with " (skip)" after it if pf uses no rules there. Our rules let out
// everything on the loopback interface and on tun anyway. ok is false if
// there is no line.
func parseSkipped(out, tun string) (skipped []string, ok bool) {
	for _, line := range strings.Split(out, "\n") {
		name, flags, _ := strings.Cut(strings.TrimSpace(line), " ")
		ok = ok || name != ""
		if strings.Contains(flags, "skip") && name != "lo0" && name != "lo" && name != tun {
			skipped = append(skipped, "set skip on "+name)
		}
	}
	return skipped, ok
}

// token is our enable reference of pf. The kernel forgets all of them when
// the computer starts, so one from another run must never be released: its
// number may be another program's by then.
type token struct {
	Token string `json:"token"`
	Boot  string `json:"boot"`
}

func (p *PF) tokenPath() string { return filepath.Join(p.dir, p.token) }

// loadToken returns "" if there is none from this run of the computer.
func (p *PF) loadToken() (string, error) {
	b, err := os.ReadFile(p.tokenPath())
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var t token
	if json.Unmarshal(b, &t) != nil || !tokenRE.MatchString(t.Token) {
		return "", nil // not ours to release, whatever it is
	}
	boot, err := p.boot()
	if err != nil {
		return "", err
	}
	if t.Boot != boot {
		return "", nil
	}
	return t.Token, nil
}

var (
	tokenRE    = regexp.MustCompile(`^[0-9]+$`)
	newTokenRE = regexp.MustCompile(`Token\s*:\s*([0-9]+)`)
)

// held reports whether pf still lists the token: "pfctl -d" by another
// program releases all of them.
func held(references, tok string) bool {
	for _, line := range strings.Split(references, "\n") {
		for _, field := range strings.Fields(line) {
			if field == tok {
				return true
			}
		}
	}
	return false
}

// enable makes sure that pf is enabled and that one reference to that is
// ours. pf then stays enabled until every program that asked for it has
// released its own reference.
func (p *PF) enable() error {
	tok, err := p.loadToken()
	if err != nil {
		return fmt.Errorf("our reference to pf cannot be read: %w", err)
	}
	if tok != "" {
		out, stderr, err := p.pfctl("", "-s", "References")
		if err != nil {
			return err
		}
		if held(out+"\n"+stderr, tok) {
			info, _, err := p.pfctl("", "-s", "info")
			if err != nil {
				return err
			}
			if enabled, _ := parseInfo(info); enabled {
				return nil
			}
			// Held but not enabled should not happen. Give it back before
			// asking again, so that we never hold two.
			if _, _, err := p.pfctl("", "-X", tok); err != nil {
				return err
			}
		}
		// Otherwise it is gone, so there is nothing to release.
	}
	boot, err := p.boot()
	if err != nil {
		return err
	}
	out, stderr, err := p.pfctl("", "-E")
	if err != nil {
		return err
	}
	m := newTokenRE.FindStringSubmatch(out + "\n" + stderr)
	if m == nil {
		return fmt.Errorf("pfctl -E did not return a token, so pf may be enabled with a reference that nobody can release: %.200q", stderr)
	}
	b, err := json.Marshal(token{Token: m[1], Boot: boot})
	if err == nil {
		err = account.WriteFile(p.tokenPath(), b)
	}
	if err != nil {
		// A reference that is not written down could never be released.
		_, _, rerr := p.pfctl("", "-X", m[1])
		return errors.Join(fmt.Errorf("our reference to pf could not be saved: %w", err), rerr)
	}
	return nil
}

// Install loads our rules, enables pf and then looks whether the block is
// really there. It may be repeated, and replaces the other kind of rules at
// once: pf swaps the rules of an anchor in one step. An error leaves what is
// loaded in place, which blocks no less than before.
func (p *PF) Install(lan bool) error {
	r := p.ruleset(lan)
	if _, _, err := p.pfctl(r.text, "-a", p.anchor(), "-f", "-"); err != nil {
		return err
	}
	if err := p.enable(); err != nil {
		return err
	}
	st, err := p.State()
	switch {
	case err != nil:
		return err
	case !st.Referenced:
		return fmt.Errorf(`%w has replaced the main rules of pf, and they do not look into "com.apple/*" any more, so our rules are loaded but not used. We do not replace another program's rules. "sudo pfctl -f /etc/pf.conf" puts Apple's back, and removes the other program's`, tunservice.ErrOtherProgram)
	case !st.Enabled:
		return errors.New("pf was disabled again right after it was enabled")
	case !st.Rules || st.LAN != lan:
		return errors.New("pf does not have the rules that were just loaded")
	}
	return st.Shadowed()
}

// Remove takes our rules away and releases our reference. It goes on after an
// error, the rules first: after it nothing of ours blocks.
//
// The rules are removed by loading none: that also works when the anchor is
// not there, where "pfctl -F" may fail.
func (p *PF) Remove() error {
	_, _, err := p.pfctl("\n", "-a", p.anchor(), "-f", "-")
	if err == nil {
		var out string
		if out, err = p.ours(); err == nil && strings.TrimSpace(out) != "" {
			err = errors.New("our rules are still in pf after they were removed")
		}
	}
	return errors.Join(err, p.release())
}

// release gives up our reference, and only ours. pf is disabled by that only
// if no other program has one.
func (p *PF) release() error {
	tok, err := p.loadToken()
	if err != nil {
		return fmt.Errorf("our reference to pf cannot be read, so pf may stay enabled, which blocks nothing: %w", err)
	}
	if tok != "" {
		out, stderr, err := p.pfctl("", "-s", "References")
		if err != nil {
			return err
		}
		if held(out+"\n"+stderr, tok) {
			if _, _, err := p.pfctl("", "-X", tok); err != nil {
				return err
			}
		}
	}
	if err := os.Remove(p.tokenPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
