package tunservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/netask"
)

// The last resort for finding the account's own control server: one question
// to the DNS of the current network, outside the tunnel. Only if the owner
// turned it on, and only when the ordinary lookups and the remembered address
// (patch 95) have failed and the block is on. Our tailscaled asks for it
// (patch 96). docs/TUN.md has the design and what an attacker can do.
//
// The service still does not use the network. A small program of its own
// asks, see cmd/tailsocks-lookup, and the block lets only that out, only
// while it runs. The steps, in this order:
//
//  1. Under bmu: who asks, the owner's choice, the limit, the block.
//  2. The name from tailscaled's record, then the network and its DNS.
//  3. Under bmu: the block and the limit again, the time of this lookup is
//     saved, and the exception is opened.
//  4. The program runs, and has certainly ended.
//  5. Under bmu: the exception is closed, and that is looked at.
//  6. Only now its answer is read.
//
// Nothing here runs or waits for a time while tailscaled does not ask.

const (
	// lookupEvery is the least time between two lookups, also after a
	// failure, and across restarts of the service and of tailscaled.
	lookupEvery = 10 * time.Minute
	// lookupRetry is the least time after a request that asked nobody,
	// since those look at the system's network too.
	lookupRetry = time.Minute

	// recordName is controladdr.FileName in patch 95.
	recordName = "control-address.json"
)

// Looker is a System that can let one program of ours, and no other, ask the
// current network's DNS past the block, and that ends this exception by
// itself even if the service ends in between. Without it there is no such
// setting: see docs/TUN.md for macOS.
type Looker interface {
	// Profiles is where the tailscaled of this owner keeps a folder for each
	// of its profiles. Only the system or an administrator can change it.
	Profiles(owner string) string
	// Network finds the current network outside our tunnel and its own DNS
	// servers. If that is not certain, it is an error. It sends nothing and
	// takes some seconds at most.
	Network() (netask.Network, error)
	// OpenLookup opens the exception while the block is on, which then still
	// counts as on. After an error nothing may be asked.
	OpenLookup(lan bool, n netask.Network) error
	// CloseLookup may be repeated, also if nothing was opened. After nil the
	// exception is certainly gone. It sets up no block that is not there.
	CloseLookup(lan bool) error
	// RunLookup runs the program, if only an administrator can replace it,
	// and returns its output once it has ended. It ends with ctx.
	RunLookup(ctx context.Context, question []byte) ([]byte, error)
}

// Lookup is what MethodControlLookup returns. Both are only candidates, see
// patch 96: the server there must have the key that was remembered for URL.
type Lookup struct {
	URL       string       `json:"url"` // of the record, as patch 95 writes it
	Addresses []netip.Addr `json:"addresses"`
}

// lookedUp is lookup.json. It is written before anything is asked.
type lookedUp struct {
	At time.Time `json:"at"`
}

func (s *Service) lookupFile() string { return filepath.Join(s.dir, "lookup.json") }

// ControlLookup is for our tailscaled alone. It names the profile and never
// the server: the name is from that profile's record, which exists only after
// the server has proved its key and sent a network map. A program of the
// owner can change the URL through LocalAPI, so a free name would be a way
// out for any name it likes. The lookup ends with ctx. Its exception is then
// closed as always, and once that was opened, the limit counts.
func (s *Service) ControlLookup(ctx context.Context, p Peer, profile string) (*Lookup, error) {
	if !p.Admin {
		return nil, fmt.Errorf("%w: only tailscaled may ask for its control server", ErrDenied)
	}
	l, ok := s.sys.(Looker)
	if !ok {
		return nil, errNoLookup
	}
	if !profileRE.MatchString(profile) {
		return nil, fmt.Errorf("%.40q is not a profile", profile)
	}
	ctx, w, err := s.beginLookup(ctx, p)
	if err != nil {
		return nil, err
	}
	found, err := s.lookUp(ctx, l, w, profile)
	s.bmu.Lock()
	s.lookupStop()
	s.lookupStop = nil
	s.bmu.Unlock()

	note := "the current network's DNS was asked, and its answer is tried"
	if err != nil {
		note = err.Error()
	}
	s.mu.Lock()
	if s.shown.sameOwner(w) { // or a new owner would get it
		s.status.LookupNote = time.Now().UTC().Format(time.RFC3339) + " " + note
	}
	s.mu.Unlock()
	s.logf("looking for the control server: %s", note)
	return found, err
}

var (
	profileRE   = regexp.MustCompile(`^[0-9A-Za-z]{1,32}$`)
	errNoLookup = errors.New("this system has no lookup in the current network's DNS: its block cannot end the exception by itself if the service ends")

	errLookupEnded = errors.New("TUN or its settings changed, or tailscaled does not need the answer any more, such as in another network")
)

// beginLookup reserves the only lookup. The caller ends it with lookupStop.
func (s *Service) beginLookup(parent context.Context, p Peer) (ctx context.Context, w wanted, err error) {
	s.bmu.Lock()
	defer s.bmu.Unlock()
	if p.PID == 0 || p.PID != s.speaker.PID {
		return nil, w, fmt.Errorf("%w: process %d is not the tailscaled of this service", ErrDenied, p.PID)
	}
	w = s.spoken
	if !w.ControlLookup {
		return nil, w, errors.New("the owner of TUN has not allowed asking the current network's DNS")
	}
	if s.lookupStop != nil {
		return nil, w, errors.New("such a lookup already runs")
	}
	now := time.Now()
	if now.Before(s.lookupNext) {
		return nil, w, fmt.Errorf("the next look at the current network is in %v", s.lookupNext.Sub(now).Round(time.Second))
	}
	if err := s.lookupWait(now); err != nil {
		return nil, w, err
	}
	if err := s.lookupBlocked(w); err != nil {
		return nil, w, err
	}
	s.lookupNext = now.Add(lookupRetry)
	s.showLookupAfter(s.lookupNext)
	ctx, s.lookupStop = context.WithCancel(parent)
	return ctx, w, nil
}

// lookupWait returns nil if the last lookup is long enough ago. It needs bmu.
// A file that cannot be read, or from a time to come, counts as one just now.
func (s *Service) lookupWait(now time.Time) error {
	b, err := os.ReadFile(s.lookupFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var last lookedUp
	if err == nil {
		err = json.Unmarshal(b, &last)
	}
	if err != nil || last.At.After(now) {
		last.At = now
		if err := writeJSON(s.lookupFile(), last); err != nil {
			s.showLookupAfter(now.Add(lookupRetry))
			return fmt.Errorf("it is not known when the current network's DNS was asked last: %w", err)
		}
	}
	if wait := last.At.Add(lookupEvery).Sub(now); wait > 0 {
		s.showLookupAfter(now.Add(wait))
		return fmt.Errorf("the current network's DNS is asked at most once in %v, and again in %v", lookupEvery, wait.Round(time.Second))
	}
	return nil
}

// showLookupAfter only tells tailscaled when it would be refused, so that it
// goes on with the last address at once. The checks above decide. It is
// rounded up: at that time they refuse no more. It needs bmu.
func (s *Service) showLookupAfter(t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status.LookupAfter = t.Add(time.Second - 1).UTC().Truncate(time.Second).Format(time.RFC3339)
}

// lookupBlocked returns nil only if the kernel has our whole block now, and
// it is wanted. It needs bmu.
func (s *Service) lookupBlocked(w wanted) error {
	if s.level(w) == levelOff || s.Status().Block != BlockOn {
		return errors.New("the current network's DNS is asked only while the block is on")
	}
	if err := s.look(); err != nil {
		return fmt.Errorf("it is not certain that the block is on, so nothing is asked: %w", err)
	}
	if s.Status().Block != BlockOn {
		return errors.New("it is not certain that the block is on, so nothing is asked")
	}
	return nil
}

func (s *Service) lookUp(ctx context.Context, l Looker, w wanted, profile string) (*Lookup, error) {
	u, host, err := controlRecord(filepath.Join(l.Profiles(w.Owner), profile, recordName))
	if err != nil {
		return nil, fmt.Errorf("there is no control server whose name may be looked up: %w", err)
	}
	n, err := l.Network()
	if err != nil {
		return nil, fmt.Errorf("the current network's DNS was not asked: %w", err)
	}
	q, err := netask.NewQuestion(host, n)
	if err != nil {
		return nil, fmt.Errorf("the current network's DNS was not asked: %w", err)
	}
	line, err := q.Line()
	if err != nil {
		return nil, fmt.Errorf("the current network's DNS was not asked: %w", err)
	}
	if err := s.openLookup(ctx, l, w, n); err != nil {
		return nil, fmt.Errorf("the current network's DNS was not asked: %w", err)
	}
	rctx, cancel := context.WithTimeout(ctx, netask.Limit+time.Second)
	out, rerr := l.RunLookup(rctx, line)
	cancel()
	// Before the answer is looked at, whatever it is.
	err = func() error {
		s.bmu.Lock()
		defer s.bmu.Unlock()
		return s.closeLookup(l)
	}()
	switch {
	case err != nil:
		return nil, err
	case ctx.Err() != nil:
		return nil, fmt.Errorf("the lookup was ended: %w", errLookupEnded)
	case rerr != nil:
		return nil, fmt.Errorf("the program that asks the current network's DNS failed: %w", rerr)
	}
	addrs, err := netask.ParseAnswer(out, n.Own)
	if err != nil {
		return nil, err
	}
	return &Lookup{URL: u, Addresses: addrs}, nil
}

// openLookup takes the conditions again: the steps before it take time.
func (s *Service) openLookup(ctx context.Context, l Looker, w wanted, n netask.Network) error {
	s.bmu.Lock()
	defer s.bmu.Unlock()
	if ctx.Err() != nil {
		return errLookupEnded
	}
	if err := s.lookupBlocked(w); err != nil {
		return err
	}
	// First the time: a crash must not become another question.
	now := time.Now()
	if err := writeJSON(s.lookupFile(), lookedUp{At: now}); err != nil {
		return fmt.Errorf("when this was could not be saved: %w", err)
	}
	s.showLookupAfter(now.Add(lookupEvery))
	if err := l.OpenLookup(s.Status().BlockLAN, n); err != nil {
		return join(err, s.closeLookup(l))
	}
	return nil
}

// closeLookup needs bmu. After an error the answer may not be used. If the
// block is on, it is then set up anew as a whole and looked at, and the
// status says so. If that fails too, the block is "unknown", and guard tries
// again every second. Nothing here takes the block away, and nothing brings
// it back after "off", also not if that could not take it away.
func (s *Service) closeLookup(l Looker) error {
	st := s.Status()
	err := l.CloseLookup(st.BlockLAN)
	if err == nil {
		return nil
	}
	err = fmt.Errorf("what let the current network's DNS be asked could not be removed: %w", err)
	note, block := err.Error(), st.Block
	if st.Block == BlockOn {
		rerr := s.sys.Block(st.BlockLAN)
		if rerr == nil {
			rerr = l.CloseLookup(st.BlockLAN) // it must find nothing
		}
		if rerr == nil {
			var on, lan bool
			if on, lan, rerr = s.sys.Blocking(); rerr == nil && (!on || lan != st.BlockLAN) {
				rerr = errors.New("it is not there after it was set up")
			}
		}
		if rerr == nil {
			note, block = note+"; the whole block was set up again, and nothing else is let out now", BlockOn
		} else {
			note, block = fmt.Sprintf("%s; the block could not be set up again: %v", note, rerr), BlockUnknown
		}
	}
	s.mu.Lock()
	s.status.Block, s.status.BlockNote = block, note
	if block == BlockUnknown {
		s.status.BlockLAN = false
		if st.Block == BlockOn {
			s.retry, s.asked = true, levelOf(st.BlockLAN)
		}
	}
	s.mu.Unlock()
	s.logf("block: %s", note)
	return err
}

// endLookup ends a lookup that runs. It does not wait: the one who runs it
// closes the exception as soon as it has bmu. It needs bmu.
func (s *Service) endLookup() {
	if s.lookupStop != nil {
		s.lookupStop()
	}
}

var keyRE = regexp.MustCompile(`^mkey:[0-9a-f]{64}$`)

// controlRecord reads what patch 95 remembered about the account's own
// control server, and checks it as strictly as tailscaled does. Without a key
// there is no lookup: what it finds could not be checked. Its errors are in
// the status for every user, so they never have the server's name.
func controlRecord(path string) (u, host string, err error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return "", "", err
	}
	if !fi.Mode().IsRegular() || fi.Size() > netask.MaxLine {
		return "", "", fmt.Errorf("%s is not a small file", path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	var r struct {
		URL     string     `json:"url"`
		Address netip.Addr `json:"address"`
		Key     string     `json:"key"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return "", "", fmt.Errorf("%s: %w", path, err)
	}
	if !r.Address.IsValid() || !keyRE.MatchString(r.Key) || strings.Trim(r.Key[len("mkey:"):], "0") == "" {
		return "", "", fmt.Errorf("%s has no server with a key", path)
	}
	parsed, err := url.Parse(r.URL)
	if err != nil { // the error has the URL in it
		return "", "", fmt.Errorf("%s has no URL", path)
	}
	host = parsed.Hostname()
	if parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Port() == "" ||
		r.URL != parsed.Scheme+"://"+net.JoinHostPort(host, parsed.Port()) || host != strings.ToLower(host) ||
		host == "tailscale.com" || strings.HasSuffix(host, ".tailscale.com") {
		return "", "", fmt.Errorf("%s has no control server of the account's own", path)
	}
	if netask.CheckName(host+".") != nil { // the same
		return "", "", fmt.Errorf("%s has a server without a plain name", path)
	}
	return r.URL, host, nil
}
