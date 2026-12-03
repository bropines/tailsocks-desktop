package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The DNS of a tailnet. The rules are those of Android's DnsInput.kt and
// DnsChanges.kt (c2224f4b).
//
// Tailscale only replaces all of it at once, and has no ETag for it. So each
// change is made in what was read right before it, also with the parts that we
// do not know. Another change in that moment can still be lost.
var (
	tsDNS    = reads("dns", "/api/v2/tailnet/{}/dns/configuration")
	tsSetDNS = changes("dns", http.MethodPost, "/api/v2/tailnet/{}/dns/configuration")
)

var dnsActions = []string{
	protocol.AdminDNSServers, protocol.AdminDNSSplit, protocol.AdminDNSSearch, protocol.AdminDNSMagic,
	protocol.AdminDNSOverride,
}

func init() {
	for _, action := range dnsActions {
		addKind(action, kind{targets: 1, check: checkDNS, look: lookDNS, apply: applyDNS})
	}
}

// rawFields is an object with also what we do not know.
type rawFields = map[string]json.RawMessage

type dnsDoc struct {
	raw         rawFields
	servers     []rawFields
	split       map[string][]rawFields
	preferences rawFields
	all         protocol.AdminDNSAll
}

func isNull(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) == 0 || bytes.Equal(raw, []byte("null"))
}

// parseDNS needs all of it: a change would lose what it did not understand.
func parseDNS(body []byte) (d dnsDoc, err error) {
	failed := unclear("the DNS configuration")
	if json.Unmarshal(body, &d.raw) != nil {
		return d, failed
	}
	known := false
	for name, to := range map[string]any{
		"nameservers": &d.servers, "splitDNS": &d.split, "searchPaths": &d.all.Search, "preferences": &d.preferences,
	} {
		raw, ok := d.raw[name]
		known = known || ok
		if !isNull(raw) && json.Unmarshal(raw, to) != nil {
			return d, failed
		}
	}
	if !known {
		return d, failed
	}
	for name, to := range map[string]**bool{"magicDNS": &d.all.Magic, "overrideLocalDNS": &d.all.Override} {
		if raw := d.preferences[name]; !isNull(raw) && json.Unmarshal(raw, to) != nil {
			return d, failed
		}
	}
	ok := true
	d.all.Servers, ok = resolvers(d.servers)
	d.all.Split = []protocol.AdminSplit{}
	for _, domain := range slices.Sorted(maps.Keys(d.split)) {
		servers, readable := resolvers(d.split[domain])
		ok = ok && readable && exact([]string{domain})
		d.all.Split = append(d.all.Split, protocol.AdminSplit{Domain: domain, Servers: servers})
	}
	if d.all.Search = notNil(d.all.Search); !ok || len(d.split) > maxValues || !exact(d.all.Search) {
		return d, failed
	}
	return d, nil
}

func resolvers(all []rawFields) (out []protocol.AdminResolver, ok bool) {
	out = []protocol.AdminResolver{}
	for _, raw := range all {
		var r protocol.AdminResolver
		if json.Unmarshal(raw["address"], &r.Address) != nil || r.Address == "" || !exact([]string{r.Address}) {
			return out, false
		}
		if flag := raw["useWithExitNode"]; !isNull(flag) && json.Unmarshal(flag, &r.ExitNode) != nil {
			return out, false
		}
		out = append(out, r)
	}
	return out, len(out) <= maxValues
}

func readDNS(ctx context.Context, b backend) (d dnsDoc, err error) {
	t, ok := b.(tailscale)
	if !ok {
		return d, unsupported("the DNS of a Headscale is only in its configuration file")
	}
	res, err := t.s.read(ctx, tsDNS, request{args: []string{t.tailnet()}})
	if err != nil {
		return d, err
	}
	return parseDNS(res.body)
}

func (c *Console) DNS(ctx context.Context, p protocol.AdminListParams) (out protocol.AdminDNS, err error) {
	one, info, err := single(ctx, c, p, "dns", func(ctx context.Context, b backend) (protocol.AdminDNSAll, error) {
		d, err := readDNS(ctx, b)
		return d.all, err
	})
	return protocol.AdminDNS{List: info, DNS: one}, err
}

// single is a list for what there is only one of.
func single[T any](ctx context.Context, c *Console, p protocol.AdminListParams, name string,
	read func(context.Context, backend) (T, error),
) (one T, info protocol.AdminListed, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return one, info, err
	}
	all, info, err := list(ctx, s, name, maxAge(p.Refresh), func(ctx context.Context, b backend) ([]T, int, error) {
		one, err := read(ctx, b)
		return []T{one}, 0, err
	})
	if err != nil {
		return one, info, err
	}
	return all[0], info, nil
}

// checkResolver is for an IP address, or a URL of DNS over HTTPS. It looks up
// nothing.
func checkResolver(s string) (string, error) {
	s = strings.TrimSpace(s)
	if ip, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")); err == nil && ip.Zone() == "" {
		return ip.String(), nil
	}
	u, err := url.Parse(s)
	if err == nil && strings.EqualFold(u.Scheme, "https") && u.Hostname() != "" && u.User == nil && clean(s) == s &&
		!strings.ContainsAny(s, " \t") {
		return s, nil
	}
	return "", fmt.Errorf("a nameserver is an IP address, or an https address for DNS over HTTPS: %.80q is none", s)
}

var domainText = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

func checkDomain(s string) (string, error) {
	s = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
	if len(s) > 253 || !domainText.MatchString(s) {
		return "", fmt.Errorf("%.80q is no domain", s)
	}
	return s, nil
}

func checkBool(value string) error {
	if value != "true" && value != "false" {
		return errors.New("the value must be true or false")
	}
	return nil
}

func checkDNS(p *protocol.AdminChangeParams) error {
	if p.Action != protocol.AdminDNSSplit && p.Targets[0] != protocol.AdminTailnet {
		return errors.New("this change is for the whole tailnet")
	}
	switch p.Action {
	case protocol.AdminDNSMagic, protocol.AdminDNSOverride:
		return checkBool(p.Value)
	case protocol.AdminDNSSearch:
		var all []string
		for _, domain := range p.Values {
			domain, err := checkDomain(domain)
			if err != nil {
				return err
			}
			if slices.Contains(all, domain) {
				return fmt.Errorf("%s is there twice", domain)
			}
			all = append(all, domain)
		}
		p.Values = all
		return checkCount(len(all))
	}
	// What the server already has can stay as it is, see planDNS.
	p.Resolvers = slices.Clone(p.Resolvers)
	for n := range p.Resolvers {
		if address, err := checkResolver(p.Resolvers[n].Address); err == nil {
			p.Resolvers[n].Address = address
		}
		same := func(r protocol.AdminResolver) bool { return strings.EqualFold(r.Address, p.Resolvers[n].Address) }
		if slices.ContainsFunc(p.Resolvers[:n], same) {
			return fmt.Errorf("%.80q is there twice", p.Resolvers[n].Address)
		}
	}
	return checkCount(len(p.Resolvers))
}

func checkCount(n int) error {
	if n > maxValues {
		return fmt.Errorf("there can be up to %d", maxValues)
	}
	return nil
}

func lookDNS(ctx context.Context, l *looker, _ string) (protocol.AdminPlanned, error) {
	d, err := readDNS(ctx, l.b)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	planned, _, err := planDNS(d, l.params)
	return planned, err
}

// applyDNS makes the change in what it has just read, if the server still says
// what the user was asked about.
func applyDNS(ctx context.Context, b backend, c *change) (string, error) {
	d, err := readDNS(ctx, b)
	if err != nil {
		return "", notSent(err)
	}
	planned, body, err := planDNS(d, c.params)
	if err != nil {
		return "", err
	}
	if !reflect.DeepEqual(planned, c.AdminPlanned) {
		return "", &failure{code: protocol.CodeAdminChanged, text: "the DNS has just changed, and nothing was sent"}
	}
	t := b.(tailscale) // readDNS needs it too
	_, err = t.s.write(ctx, tsSetDNS, request{args: []string{t.tailnet()}, body: body})
	return "", err
}

// edit has new resolvers in the place of the old ones. One that stays keeps
// what we do not know about it.
func edit(old []rawFields, resolvers []protocol.AdminResolver) ([]rawFields, error) {
	out := []rawFields{}
	for _, r := range resolvers {
		entry := rawFields{}
		for _, was := range old {
			var address string
			if json.Unmarshal(was["address"], &address) == nil && sameResolver(address, r.Address) {
				entry = maps.Clone(was)
			}
		}
		if len(entry) == 0 {
			address, err := checkResolver(r.Address)
			if err != nil {
				return nil, bad(err)
			}
			entry["address"] = encoded(address)
		}
		if r.ExitNode != nil {
			entry["useWithExitNode"] = encoded(*r.ExitNode)
		}
		out = append(out, entry)
	}
	return out, nil
}

// sameResolver also knows another way to write an IP address.
func sameResolver(a, b string) bool {
	if x, err := netip.ParseAddr(a); err == nil {
		y, err := netip.ParseAddr(b)
		return err == nil && x == y
	}
	return a == b
}

// encoded is for a text, a bool, or what has come from JSON.
func encoded(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // a mistake in the code
	}
	return b
}

func shown(all []protocol.AdminResolver) (out []string) {
	for _, r := range all {
		text := r.Address
		if r.ExitNode != nil && *r.ExitNode {
			text += " (useWithExitNode)"
		}
		out = append(out, text)
	}
	return out
}

// unknownValue is in Before if a value is not known.
const unknownValue = "?"

func shownBool(b *bool) []string {
	if b == nil {
		return []string{unknownValue}
	}
	return []string{fmt.Sprint(*b)}
}

// planDNS says what a change would do, and returns the whole new
// configuration.
func planDNS(d dnsDoc, p protocol.AdminChangeParams) (out protocol.AdminPlanned, body rawFields, err error) {
	out = protocol.AdminPlanned{ID: p.Targets[0], Name: p.Targets[0]}
	warn := func(code string) { out.Warnings = append(out.Warnings, protocol.AdminWarning{Code: code}) }
	isOff := func(b *bool) bool { return b != nil && !*b }
	body = maps.Clone(d.raw)
	setPreference := func(name string, old *bool) {
		preferences := rawFields{}
		maps.Copy(preferences, d.preferences)
		preferences[name] = encoded(p.Value == "true")
		body["preferences"] = encoded(preferences)
		out.Before, out.After = shownBool(old), []string{p.Value}
	}
	switch p.Action {
	case protocol.AdminDNSServers:
		servers, err := edit(d.servers, p.Resolvers)
		if err != nil {
			return out, nil, err
		}
		after, _ := resolvers(servers)
		body["nameservers"] = encoded(servers)
		out.Before, out.After = shown(d.all.Servers), shown(after)
		if len(d.servers) > 0 && len(servers) == 0 && (!isOff(d.all.Magic) || !isOff(d.all.Override)) {
			warn(protocol.AdminWarnDNSNone)
		}
	case protocol.AdminDNSSplit:
		// The server's way to write the domain, or a new one.
		domain, split := p.Targets[0], map[string][]rawFields{}
		maps.Copy(split, d.split)
		if _, ok := split[domain]; !ok {
			if domain, err = checkDomain(domain); err != nil {
				return out, nil, bad(err)
			}
		}
		servers, err := edit(d.split[domain], p.Resolvers)
		if err != nil {
			return out, nil, err
		}
		before, _ := resolvers(d.split[domain])
		after, _ := resolvers(servers)
		if split[domain] = servers; len(servers) == 0 {
			delete(split, domain)
		}
		body["splitDNS"] = encoded(split)
		out.Name, out.Before, out.After = domain, shown(before), shown(after)
	case protocol.AdminDNSSearch:
		body["searchPaths"] = encoded(notNil(p.Values))
		out.Before, out.After = slices.Clone(d.all.Search), slices.Clone(p.Values)
	case protocol.AdminDNSMagic:
		setPreference("magicDNS", d.all.Magic)
		if p.Value == "false" {
			warn(protocol.AdminWarnMagicOff)
		} else if len(d.servers) == 0 {
			warn(protocol.AdminWarnMagicNeeds)
		}
	case protocol.AdminDNSOverride:
		setPreference("overrideLocalDNS", d.all.Override)
		if p.Value == "true" && len(d.servers) == 0 {
			warn(protocol.AdminWarnDNSNone)
		}
	}
	if slices.Equal(out.Before, out.After) {
		out.Skip, out.Warnings = protocol.AdminSkipUnchanged, nil
	}
	return out, body, nil
}
