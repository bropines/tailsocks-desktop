// Package redact hides secrets and private data in texts that somebody else
// may read. It never changes a file.
//
// Keys hides what must never be shown:
//   - auth keys, API keys and the like: tskey-…, hskey-…
//   - tokens of AI agents: tsmcp-…
//   - private keys as Tailscale writes them: privkey:…, nlpriv:…, chalpriv:…
//   - addresses of TailCat tunnels, which have the key, and psk:…
//   - codes: tsremote:… of a pairing, TSP2:… of a TV, and six digits after
//     the word "code"
//   - user names and passwords in addresses (http://user:password@host)
//   - Basic, Bearer, Negotiate, NTLM and Digest credentials
//   - the value after a name such as password, token, secret, cookie,
//     authorization or auth key
//
// Filter.Hide hides that and:
//   - public keys of nodes: nodekey:…, discokey:…, d:…, mkey:…, nlpub:…, tlpub:…
//   - everything after the host in links, because a login link is nothing
//     but its path, also without https:// for /a/…, /register/… and /auth/…
//   - email addresses and stable node IDs
//   - device and tailnet names below .ts.net and .beta.tailscale.net
//   - public IP addresses, and MAC addresses. These stay, because they are
//     needed to find problems: loopback, private, link-local, 100.64.0.0/10,
//     fc00::/7, multicast, and "any".
//   - anything else of 32 characters or more that could be a key
//   - the values that the caller knows, such as the names of this user and
//     this computer, of a tailnet with its own domain, or the user's folder.
//     They need at least four characters.
//
// Its limits: it only knows these forms. Names of other devices without the
// tailnet's domain, host names of other services, short forms of public keys
// such as [AbCdE], addresses in other forms such as 1-2-3-4, and what a
// program writes in its own words stay. Of a value with spaces only the first
// word is hidden. A secret that is spread over two lines is not recognised. It
// also hides harmless things: the path of every link, long names of functions,
// and version numbers that look like addresses. So a person should still read
// a text before giving it away.
package redact

import (
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type rule struct {
	re   *regexp.Regexp
	with string
	// any says which texts, in lower case, one must be there for a match.
	// Most lines have none, and to look for them is much quicker.
	any []string
}

// Each rule leaves a mark, so that a reader sees that there was something.
var keyRules = []rule{
	{regexp.MustCompile(`(?i)\b(?:tskey|hskey)-[A-Za-z0-9_-]+`), "[key]", []string{"tskey-", "hskey-"}},
	// Without \b: whatever comes before it, this is always a token.
	{regexp.MustCompile(`(?i)tsmcp-[A-Za-z0-9_-]+`), "[key]", []string{"tsmcp-"}},
	{regexp.MustCompile(`\b(?:privkey|psk|nlpriv|chalpriv|chalpub|client-secret):[0-9A-Za-z+/=_-]+`), "[key]", []string{"privkey:", "psk:", "nlpriv:", "chalpriv:", "chalpub:", "client-secret:"}},
	{regexp.MustCompile(`\btc[A-Za-z0-9_-]{40,}`), "[key]", []string{"tc"}},
	{regexp.MustCompile(`(?i)\btsremote:[^\s"'<>]+`), "[key]", []string{"tsremote:"}},
	{regexp.MustCompile(`(?i)\btsp[0-9]{1,3}:[0-9a-z]+`), "[key]", []string{"tsp"}},
	{regexp.MustCompile(`(?i)(\bcode\\?["']?\s*[=:]\s*\\?["']?)[0-9]{6}\b`), "${1}[code]", []string{"code"}},
	// The last @ counts: a password that was not escaped may hold one.
	{regexp.MustCompile(`://[^\s"'<>]+@`), "://[password]@", []string{"://"}},
	{regexp.MustCompile(`\b((?i:basic|bearer|negotiate|ntlm|digest))\s+[A-Za-z0-9+/=_.~-]{6,}`), "$1 [password]", []string{"basic", "bearer", "negotiate", "ntlm", "digest"}},
	{regexp.MustCompile(`(?i)((?:auth[-_ ]?key|pass(?:word|wd|phrase)|secret|token|authorization|cookie|api[-_ ]?key|credential)s?\\?["']?\s*[=:]\s*\\?["']?)(?:(?:basic|bearer|negotiate|ntlm|digest)\s+)?[^\s"',;&\\)}]+`), "${1}[password]", []string{"key", "pass", "secret", "token", "authorization", "cookie", "credential"}},
	{regexp.MustCompile(`(?i)(--?(?:auth[-_]?key|password|secret|token)\s+)[^\s"',;&)]+`), "${1}[password]", []string{"key", "pass", "secret", "token", "authorization", "cookie", "credential"}},
}

var privateRules = []rule{
	// Links first: the mark of another rule may have a space.
	{regexp.MustCompile(`(\b[A-Za-z][A-Za-z0-9+.-]*://[^\s"'?#/\\]+)[/?#][^\s"']+`), "$1/[link]", []string{"://"}},
	{regexp.MustCompile(`\b(?:nodekey|discokey|mkey|nlpub|tlpub):[0-9A-Za-z+/=_-]+`), "[node key]", []string{"nodekey:", "discokey:", "mkey:", "nlpub:", "tlpub:"}},
	{regexp.MustCompile(`\bd:[0-9a-f]{16}\b`), "[node key]", []string{"d:"}},
	{regexp.MustCompile(`\b(login\.tailscale\.com)/[^\s"']+`), "$1/[link]", []string{"login.tailscale.com/"}},
	{regexp.MustCompile(`(/(?:a|register|auth)/)[A-Za-z0-9:_=-]{6,}`), "$1[link]", []string{"/a/", "/register/", "/auth/"}},
	{regexp.MustCompile(`[\p{L}\p{N}._%+-]+@[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)+`), "[email]", []string{"@"}},
	{regexp.MustCompile(`\bn[A-Za-z0-9]{6,}(?:CNTRL|DEVEL)\b`), "[node ID]", []string{"cntrl", "devel"}},
	{regexp.MustCompile(`(?i)(?:[\p{L}\p{N}_-]+\.)+(?:ts\.net|beta\.tailscale\.net)\b`), "[tailnet name]", []string{"ts.net", "beta.tailscale.net"}},
}

var (
	ipv4 = regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}`)
	// Also times and what only looks like an address. See address6.
	ipv6 = regexp.MustCompile(`(?i)[0-9a-f]{0,4}(?::[0-9a-f]{0,4}){2,}(?:\.\d{1,3}){0,3}`)

	base64Key = regexp.MustCompile(`[A-Za-z0-9+/]{42,}=`)
	long      = regexp.MustCompile(`[A-Za-z0-9+_=-]{32,}`)
)

// Keys hides what must never be shown, see the package.
func Keys(s string) string { return apply(keyRules, s) }

func apply(rules []rule, s string) string {
	lower := strings.ToLower(s)
	for _, r := range rules {
		if slices.ContainsFunc(r.any, func(part string) bool { return strings.Contains(lower, part) }) {
			s = r.re.ReplaceAllString(s, r.with)
		}
	}
	return s
}

// Filter also hides private data. The zero one knows no values.
type Filter struct {
	known *regexp.Regexp
	with  map[string]string // by the value in lower case
}

// minKnown protects the text: shorter values are in too many words.
const minKnown = 4

// New makes a filter that also replaces the known values, whatever their case.
func New(known map[string]string) *Filter {
	f := &Filter{with: map[string]string{}}
	var all []string
	for value, with := range known {
		if utf8.RuneCountInString(value) < minKnown {
			continue
		}
		// As it is, and as %q and JSON write it, for example C:\\Users.
		for _, v := range []string{value, strings.ReplaceAll(value, `\`, `\\`)} {
			v = strings.ToLower(v)
			if _, ok := f.with[v]; !ok {
				f.with[v] = with
				all = append(all, v)
			}
		}
	}
	if len(all) > 0 {
		slices.SortFunc(all, func(a, b string) int { return len(b) - len(a) }) // the longest wins
		for i, v := range all {
			all[i] = regexp.QuoteMeta(v)
		}
		f.known = regexp.MustCompile(`(?i)` + strings.Join(all, "|"))
	}
	return f
}

// Hide hides secrets and private data, see the package.
func (f *Filter) Hide(s string) string {
	s = apply(privateRules, Keys(s))
	if f.known != nil {
		s = replace(f.known, s, func(before, value, after string) string {
			b, _ := utf8.DecodeLastRuneInString(before)
			a, _ := utf8.DecodeRuneInString(after)
			with, ok := f.with[strings.ToLower(value)]
			if !ok || word(b) || word(a) { // only a part of another word
				return value
			}
			return with
		})
	}
	// IPv6 first: an address may end like an IPv4 one.
	if strings.Contains(s, "::") || strings.Count(s, ":") >= 5 {
		s = ipv6.ReplaceAllStringFunc(s, address6)
	}
	if strings.Count(s, ".") >= 3 {
		s = ipv4.ReplaceAllStringFunc(s, address4)
	}
	if hasLong(s) {
		s = base64Key.ReplaceAllString(s, "[long value]")
		s = long.ReplaceAllString(s, "[long value]")
	}
	return s
}

// hasLong says whether there may be something for base64Key or long.
func hasLong(s string) bool {
	n := 0
	for _, c := range []byte(s) {
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', strings.IndexByte("+/_=-", c) >= 0:
			if n++; n == 32 {
				return true
			}
		default:
			n = 0
		}
	}
	return false
}

func word(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func replace(re *regexp.Regexp, s string, f func(before, value, after string) string) string {
	var out strings.Builder
	last := 0
	for _, m := range re.FindAllStringIndex(s, -1) {
		out.WriteString(s[last:m[0]])
		out.WriteString(f(s[:m[0]], s[m[0]:m[1]], s[m[1]:]))
		last = m[1]
	}
	out.WriteString(s[last:])
	return out.String()
}

const publicIP = "[public IP]"

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// Local says whether an address has no meaning outside of its own network.
func Local(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsMulticast() ||
		ip.IsUnspecified() || cgnat.Contains(ip)
}

func address4(s string) string {
	if ip, err := netip.ParseAddr(s); err != nil || Local(ip) {
		return s
	}
	return publicIP
}

// address6 gets an address that may have a colon too much at its ends, such as
// in "2001:db8::1: refused", or something else with colons.
func address6(s string) string {
	for _, part := range []string{s, strings.TrimSuffix(s, ":"), strings.TrimPrefix(s, ":"), strings.Trim(s, ":")} {
		if ip, err := netip.ParseAddr(part); err == nil && ip.Is6() {
			if Local(ip) {
				return s
			}
			return strings.Replace(s, part, publicIP, 1)
		}
	}
	// Such as a MAC address, or an address with something in front of it. A
	// time has two colons. Better hide too much.
	if strings.Contains(strings.Trim(s, ":"), "::") || strings.Count(s, ":") >= 5 {
		return "[address]"
	}
	return s
}
