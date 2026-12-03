package policy

// "Policy and map for an AI agent". The text is that of Android's
// PolicyExport.kt (c2224f4b). Android puts everything in, but here each part is
// a choice, and logins and addresses are hidden unless the user shows them.

import (
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/redact"
)

// Show says how something private is written. The zero value hides it.
type Show string

const (
	Hide Show = ""
	// The same made-up value each time, so that it stays clear what belongs
	// together.
	Replace  Show = "replace"
	ShowReal Show = "real"
)

// ExportOptions says what goes into the text. Nothing does unless it is set.
type ExportOptions struct {
	Tailnet bool `json:"tailnet,omitempty"` // its name and domain only if Logins is ShowReal
	Users   bool `json:"users,omitempty"`
	Groups  bool `json:"groups,omitempty"`
	Devices bool `json:"devices,omitempty"` // their own names too
	Policy  bool `json:"policy,omitempty"`
	// The policy's comments. They are free text, where only the usual forms
	// of logins, addresses and keys are found. A person has to read them.
	Comments bool `json:"comments,omitempty"`
	// Logins, email addresses, their domains and the names of users.
	Logins Show `json:"logins,omitempty"`
	// IP addresses and prefixes, apart from the tailnet's own ranges and
	// those for everything.
	Addresses Show `json:"addresses,omitempty"`
	Russian   bool `json:"russian,omitempty"`
}

// Map is what the text is made of. Keys, and what the page is not allowed to
// show, have no place in it.
type Map struct {
	Tailnet Tailnet `json:"tailnet"`
	Name    string  `json:"name,omitempty"`
	Domain  string  `json:"domain,omitempty"` // of MagicDNS
	Policy  string  `json:"policy"`
	// Tailscale: the policy is managed elsewhere, for example with Git.
	External bool `json:"external,omitempty"`
	// Headscale: its version, and if its policy is a file. nil is not known.
	Version string `json:"version,omitempty"`
	InFile  *bool  `json:"inFile,omitempty"`
}

const (
	docsTailscale = "https://tailscale.com/docs"
	docsSyntax    = docsTailscale + "/reference/syntax/policy-file"
	docsHeadscale = "https://headscale.net/stable"
	docsTailSocks = "https://bropines.github.io/tailsocks"
)

// Export writes the text for an AI agent. It sends nothing. Keys in usual
// forms are always removed, also from comments. These are not recognised, so
// the user must read the text first: names of devices, hosts, groups and tags,
// domains of services, and anything written in another way.
//
//	text := policy.Export(m, policy.ExportOptions{
//		Policy: true, Devices: true, Logins: policy.Replace,
//	}, time.Now())
func Export(m Map, o ExportOptions, now time.Time) string {
	w := &exportEnglish
	if o.Russian {
		w = &exportRussian
	}
	e := &exporter{words: w, options: o, hidden: newHider(&m, &o)}
	e.task(&m)
	e.choices()
	if o.Tailnet {
		e.tailnet(&m, now)
	}
	if o.Users {
		e.users(&m)
	}
	f, issue := parse(m.Policy)
	if o.Groups {
		e.groups(f)
	}
	if o.Devices {
		e.devices(&m)
	}
	if o.Policy {
		e.policy(m.Policy, f, issue)
	}
	return redact.Keys(e.out.String())
}

type exporter struct {
	out     strings.Builder
	words   *exportWords
	options ExportOptions
	hidden  *hider
}

func (e *exporter) line(s string) { e.out.WriteString(s + "\n") }

// linef is for texts with a place for something.
func (e *exporter) linef(format string, args ...any) { e.line(fmt.Sprintf(format, args...)) }

func (e *exporter) task(m *Map) {
	w, headscale := e.words, m.Tailnet.Headscale
	title, task := w.title, w.task
	if headscale {
		title, task = w.titleHeadscale, w.taskHeadscale
	}
	e.line("# " + title)
	e.line("")
	e.line(task)
	e.line("")
	link := func(label, url string) { e.line("- [" + label + "](" + url + ")") }
	if headscale {
		link(w.linkHeadscalePolicy, docsHeadscale+"/ref/policy/")
		link(w.linkHeadscaleFeatures, docsHeadscale+"/about/features/")
	}
	link(w.linkSyntax, docsSyntax)
	link(w.linkACLs, docsTailscale+"/features/access-control/acls")
	link(w.linkGrants, docsTailscale+"/features/access-control/grants")
	link(w.linkTags, docsTailscale+"/features/tags")
	link(w.linkTests, docsSyntax+"#tests")
	if !headscale {
		// Tailscale's page has roles that Headscale does not have.
		link(w.linkAutogroups, docsTailscale+"/reference/targets-and-selectors#autogroups")
	}
	remote := docsTailSocks + "/remote-management/"
	if e.options.Russian {
		remote = docsTailSocks + "/ru/remote-management/"
	}
	link(w.linkRemote, remote)
	e.line("")
	e.line(w.taskEnd)
	e.line("")
}

// choices tells the agent what is missing, so that it does not take the rest
// for everything.
func (e *exporter) choices() {
	w, o := e.words, &e.options
	heading := func(s string) string { return strings.TrimSuffix(s, " (%d)") }
	var out []string
	for _, p := range []struct {
		in   bool
		name string
	}{
		{o.Tailnet, w.tailnet}, {o.Users, heading(w.users)}, {o.Groups, w.groups},
		{o.Devices, heading(w.devices)}, {o.Policy, w.policy}, {!o.Policy || o.Comments, w.noComments},
	} {
		if !p.in {
			out = append(out, p.name)
		}
	}
	written := false
	if len(out) > 0 {
		e.linef(w.leftOut, strings.Join(out, "; "))
		written = true
	}
	logins, addresses, _ := strings.Cut(w.notEverything, "|")
	for _, s := range []struct {
		show Show
		text string
	}{{Hide, w.hidden}, {Replace, w.replaced}} {
		var what []string
		if o.Logins.known() == s.show {
			what = append(what, logins)
		}
		if o.Addresses.known() == s.show {
			what = append(what, addresses)
		}
		if len(what) > 0 {
			e.linef(s.text, strings.Join(what, ", "))
			written = true
		}
	}
	if written {
		e.line("")
	}
}

// known hides what has an unknown value.
func (s Show) known() Show {
	if s == Replace || s == ShowReal {
		return s
	}
	return Hide
}

func (e *exporter) tailnet(m *Map, now time.Time) {
	w := e.words
	e.line("## " + w.tailnet)
	e.line("")
	// Both often have the name or email address of a person in them.
	if e.options.Logins == ShowReal {
		if m.Name != "" && m.Name != "-" {
			e.linef("- "+w.name, clip(m.Name, maxText))
		}
		if m.Domain != "" {
			e.linef("- "+w.dns, clip(m.Domain, maxText))
		}
	}
	if m.Tailnet.Headscale {
		version := clip(m.Version, 60)
		if version == "" {
			version = w.unknown
		}
		e.linef("- "+w.headscale, version)
		if m.InFile != nil && *m.InFile {
			e.line("- " + w.inFile)
		} else if m.InFile != nil {
			e.line("- " + w.inDatabase)
		}
		e.line("- " + w.noRoles)
	} else {
		e.line("- " + w.tailscale)
		if m.External {
			e.line("- " + w.external)
		}
	}
	e.linef("- "+w.made, now.UTC().Format("2006-01-02 15:04 UTC"))
	e.line("")
}

func (e *exporter) table(columns string) {
	cells := strings.Split(columns, "|")
	e.row(cells)
	e.line("|" + strings.Repeat(" --- |", len(cells)))
}

// row writes a row of a table. A | would end its cell.
func (e *exporter) row(cells []string) {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = strings.ReplaceAll(strings.ReplaceAll(clip(c, maxText), `\`, `\\`), "|", `\|`)
	}
	e.line("| " + strings.Join(out, " | ") + " |")
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func (e *exporter) users(m *Map) {
	w, users := e.words, m.Tailnet.Users
	e.linef("## "+w.users, len(users))
	e.line("")
	switch {
	case users == nil:
		e.line(w.notLoaded)
	case len(users) == 0:
		e.line(w.none)
	default:
		e.table(w.userColumns)
		sorted := slices.Clone(users)
		slices.SortStableFunc(sorted, func(a, b User) int {
			return strings.Compare(strings.ToLower(a.Login), strings.ToLower(b.Login))
		})
		for _, u := range sorted {
			role := orDash(u.Role)
			switch {
			case u.Type == "shared":
				role = w.sharedIn
			case m.Tailnet.Headscale:
				role = "—"
			}
			name := "—"
			if e.options.Logins == ShowReal {
				name = orDash(e.hidden.hide(u.Name))
			}
			e.row([]string{e.hidden.login(u.Login), name, role})
		}
	}
	e.line("")
}

func (e *exporter) groups(f *File) {
	w := e.words
	e.line("## " + w.groups)
	e.line("")
	if f == nil {
		e.line(w.unparsed)
		e.line("")
		return
	}
	groups := f.Model().Groups
	if len(groups) == 0 {
		e.line(w.none)
	}
	for _, g := range groups {
		members := make([]string, len(g.Values))
		for i, v := range g.Values {
			members[i] = clip(e.hidden.login(v), maxText)
		}
		text := strings.Join(members, ", ")
		if text == "" {
			text = w.none
		}
		e.line("- " + strings.ReplaceAll(clip(e.hidden.hide(g.Name), maxText), "`", "'") + ": " + text)
	}
	e.line("")
}

func (e *exporter) devices(m *Map) {
	w, devices := e.words, m.Tailnet.Devices
	e.linef("## "+w.devices, len(devices))
	e.line("")
	switch {
	case devices == nil:
		e.line(w.notLoaded)
	case len(devices) == 0:
		e.line(w.none)
	default:
		e.table(w.deviceColumns)
		sorted := slices.Clone(devices)
		slices.SortStableFunc(sorted, func(a, b Device) int {
			return strings.Compare(strings.ToLower(shortName(&a)), strings.ToLower(shortName(&b)))
		})
		for i := range sorted {
			e.row(e.device(&sorted[i]))
		}
	}
	e.line("")
}

// shortName is the first part of "host.tail1234.ts.net".
func shortName(d *Device) string {
	name, _, _ := strings.Cut(d.Name, ".")
	return name
}

func (e *exporter) device(d *Device) []string {
	w := e.words
	owner := "—"
	if len(d.Tags) > 0 {
		owner = strings.Join(d.Tags, ", ")
	} else if d.User != "" {
		owner = e.hidden.login(d.User)
	}
	if d.Shared {
		owner += "; " + w.sharedIn
	}
	if d.Authorized != nil && !*d.Authorized {
		owner += "; " + w.notAuthorized
	}
	online := w.unknown
	switch {
	case d.Online != nil && *d.Online:
		online = w.online
	case d.LastSeen != "":
		online = fmt.Sprintf(w.lastSeen, d.LastSeen)
	case d.Online != nil:
		online = w.offline
	}
	state := func(route string) string {
		if slices.Contains(d.EnabledRoutes, route) {
			return w.approved
		}
		if d.EnabledRoutes == nil {
			return w.unknown
		}
		return w.notApproved
	}
	exit, subnets := w.unknown, w.unknown
	if d.AdvertisedRoutes != nil {
		exit = "—"
		var list []string
		for _, r := range d.AdvertisedRoutes {
			switch {
			case r != "0.0.0.0/0" && r != "::/0":
				list = append(list, e.hidden.hide(r)+" ("+state(r)+")")
			case exit == "—":
				exit = fmt.Sprintf(w.advertised, state(r))
			}
		}
		subnets = orDash(strings.Join(list, ", "))
	}
	expiry := orDash(d.Expires)
	if d.NoExpiry {
		expiry = w.noExpiry
	}
	v4, v6 := "—", "—"
	for _, a := range d.Addresses {
		if strings.Contains(a, ":") && v6 == "—" {
			v6 = e.hidden.hide(a)
		} else if !strings.Contains(a, ":") && v4 == "—" {
			v4 = e.hidden.hide(a)
		}
	}
	return []string{
		orDash(e.hidden.hide(shortName(d))), owner, orDash(d.OS), orDash(d.ClientVersion),
		v4, v6, online, exit, subnets, expiry,
	}
}

func (e *exporter) policy(text string, f *File, issue *Issue) {
	w, o := e.words, &e.options
	e.line("## " + w.policy)
	e.line("")
	if issue != nil {
		// Without its structure, strings and comments cannot be found.
		if o.Logins != ShowReal || o.Addresses != ShowReal || !o.Comments {
			e.line(w.unparsedHidden)
			return
		}
		e.line(w.unparsed)
		e.line("")
		text = strings.ToValidUTF8(text, string(utf8.RuneError))
	} else {
		text = e.hidden.policy(f, o.Comments)
	}
	fence := fenceFor(text)
	e.line(fence + "jsonc")
	e.out.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		e.line("")
	}
	e.line(fence)
}

// fenceFor returns a fence that the text cannot close: it is longer than any
// row of backticks in it.
func fenceFor(text string) string {
	longest, n := 0, 0
	for i := range len(text) {
		if text[i] != '`' {
			n = 0
			continue
		}
		n++
		longest = max(longest, n)
	}
	return strings.Repeat("`", max(3, longest+1))
}

// A hider writes logins and addresses as the user wants. It remembers what
// became of each one.
type hider struct {
	logins, addresses Show
	known             map[string]bool // logins, also those without @
	made              map[string]string
}

func newHider(m *Map, o *ExportOptions) *hider {
	h := &hider{
		logins: o.Logins.known(), addresses: o.Addresses.known(),
		known: map[string]bool{}, made: map[string]string{},
	}
	for i := range m.Tailnet.Users {
		h.known[loginKey(m.Tailnet.Users[i].Login)] = true
	}
	for i := range m.Tailnet.Devices {
		h.known[loginKey(m.Tailnet.Devices[i].User)] = true
	}
	delete(h.known, "")
	return h
}

// loginKey is the same for Headscale's "alice" and "alice@".
func loginKey(s string) string { return strings.ToLower(strings.TrimSuffix(s, "@")) }

// replacement returns the same name for the same key.
func (h *hider) replacement(kind, key string) string {
	key = kind + "\x00" + key
	if h.made[key] == "" {
		n := 1
		for k := range h.made {
			if strings.HasPrefix(k, kind+"\x00") {
				n++
			}
		}
		h.made[key] = kind + strconv.Itoa(n)
	}
	return h.made[key]
}

// A login can have any letters, and have just a name or a provider after the
// @. Only the characters that cannot be in it, or are around it, end it.
var (
	loginWord = regexp.MustCompile("[^\\s\"'`<>()\\[\\]{},;:/\\\\|]*@[^\\s\"'`<>()\\[\\]{},;:/\\\\|]*")
	v4Word    = regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}(?:/\d{1,3})?`)
	v6Word    = regexp.MustCompile(`(?i)[0-9a-f]{0,4}(?::[0-9a-f]{0,4}){2,}(?:\.\d{1,3}){0,3}(?:/\d{1,3})?`)
)

// login writes what is known to be a login, also one without @.
func (h *hider) login(s string) string {
	switch {
	case h.logins == ShowReal || s == "":
		return h.hide(s)
	case strings.Contains(s, "@") || strings.Contains(s, ":"):
		// More than a login, such as user:*@example.com. If it has no @, it
		// is a group or tag.
		return h.hide(s)
	}
	return h.plainLogin(s)
}

// plainLogin writes a login without @.
func (h *hider) plainLogin(s string) string {
	if h.logins == Hide {
		return "[login]"
	}
	return h.replacement("user", loginKey(s))
}

// hide writes all the logins and addresses in a text.
func (h *hider) hide(s string) string {
	if h.logins != ShowReal {
		if h.known[loginKey(s)] && !strings.Contains(s, "@") {
			return h.plainLogin(s)
		}
		s = loginWord.ReplaceAllStringFunc(s, h.loginIn)
	}
	if h.addresses != ShowReal {
		// IPv6 first, as it can end with an IPv4 address.
		s = v6Word.ReplaceAllStringFunc(s, h.addressIn)
		s = v4Word.ReplaceAllStringFunc(s, h.addressIn)
	}
	return s
}

func (h *hider) loginIn(s string) string {
	if h.logins == Hide {
		return "[login]"
	}
	local, domain, _ := strings.Cut(s, "@")
	if domain != "" {
		domain = h.replacement("domain", strings.ToLower(strings.TrimSuffix(domain, "."))) + ".invalid"
	}
	if local != "*" {
		local = h.replacement("user", loginKey(s))
	}
	return local + "@" + domain
}

// generalPrefixes say nothing about the user's own network.
var generalPrefixes = []netip.Prefix{
	tailnetV4, tailnetV6, netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0"),
}

func (h *hider) addressIn(s string) string {
	if p, ok := parsePrefix(s); ok && slices.Contains(generalPrefixes, p) {
		return s
	}
	kind := "address"
	if strings.Contains(s, "/") {
		kind = "network"
	}
	if strings.Contains(s, ":") {
		// Two colons can also be a time, or words in hexadecimal letters. With
		// more it is hidden in any case, such as an address with its port.
		_, isOne := parseAddress(strings.Split(s, "/")[0])
		if !isOne && strings.Count(s, ":") < 3 {
			return s
		}
		if strings.Trim(s, ":") == "" && s != "::" {
			return s
		}
	}
	if h.addresses == Hide {
		return "[" + kind + "]"
	}
	return h.replacement(kind, strings.ToLower(s))
}

// policy writes the policy with its layout. Strings are read without their
// escapes first, because "@" is also an @.
func (h *hider) policy(f *File, comments bool) string {
	var out []change
	literal := func(start, end int, text string) {
		if hidden := h.hide(text); hidden != text {
			out = append(out, change{start, end, quote(hidden)})
		} else if raw := f.text[start:end]; strings.Contains(raw, `\`) {
			// The keys below are looked for in the text as it is written.
			out = append(out, change{start, end, quote(text)})
		}
	}
	var visit func(n *node)
	visit = func(n *node) {
		if n.kind == kindString {
			literal(n.start, n.end, n.text)
		}
		for i := range n.members {
			m := &n.members[i]
			if n.kind == kindObject {
				literal(m.keyStart, m.keyEnd, m.key)
			}
			visit(m.value)
		}
	}
	visit(f.root)
	for i := 0; i < len(f.text); {
		gap := pieces(f.text, i, len(f.text))
		for _, p := range gap {
			i = p.end
			if !p.comment {
				continue
			}
			text := ""
			if comments {
				text = h.comment(f.text[p.start:p.end])
			}
			if text != f.text[p.start:p.end] {
				out = append(out, change{p.start, p.end, text})
			}
		}
		if i >= len(f.text) {
			break
		}
		if f.text[i] == '"' {
			i = stringEnd(f.text, i) // The text was parsed, so it ends.
		} else {
			_, n := utf8.DecodeRuneInString(f.text[i:])
			i += n
		}
	}
	text, err := applyChanges(f.text, out)
	if err != nil {
		return "" // Never the text itself, which shows everything.
	}
	return text
}

// comment also finds logins without @, if they are whole words.
func (h *hider) comment(s string) string {
	start, end := s[:2], ""
	body := s[2:]
	if start == "/*" {
		body, end = strings.TrimSuffix(body, "*/"), "*/"
	}
	if h.logins != ShowReal {
		for _, word := range strings.FieldsFunc(body, func(r rune) bool { return strings.ContainsRune(" \t\r\n,;:.()[]{}\"'`/\\|", r) }) {
			if h.known[loginKey(word)] && !strings.Contains(word, "@") {
				body = strings.ReplaceAll(body, word, h.plainLogin(word))
			}
		}
	}
	return start + strings.ReplaceAll(h.hide(body), "*/", "* /") + end
}
