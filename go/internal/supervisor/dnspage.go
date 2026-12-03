package supervisor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"golang.org/x/net/dns/dnsmessage"
	"tailscale.com/ipn"
	"tailscale.com/tailcfg"
	"tailscale.com/types/dnstype"
	"tailscale.com/util/dnsname"
)

const (
	// maxDNSList is for the lists of the control server, and maxDNSRecords and
	// maxDNSValue are for what anybody answers.
	maxDNSList    = 200
	maxDNSRecords = 100
	maxDNSValue   = 1000
)

// DNS only asks tailscaled what it has, and no server.
func (i *Instance) DNS(ctx context.Context) (d protocol.DNS, err error) {
	if _, err := i.connectedView(); err != nil {
		return d, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	config, err := i.lc.DNSConfig(ctx)
	if err != nil {
		return d, err
	}
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return d, err
	}
	prefs, options, err := i.inForce(ctx)
	if err != nil {
		return d, err
	}
	if config == nil { // the control server has sent nothing
		config = &tailcfg.DNSConfig{}
	}
	d = dnsInfo(config, options, prefs)
	if st.CurrentTailnet != nil {
		d.Suffix = strings.Trim(st.CurrentTailnet.MagicDNSSuffix, ".")
	}
	return d, nil
}

// inForce returns tailscaled's own settings and the options that its process
// was started with. Those of the account may be new already, while that
// process still runs without a kill switch.
func (i *Instance) inForce(ctx context.Context) (*ipn.Prefs, account.Options, error) {
	p, err := i.recorded()
	if err != nil || p.PID != i.View().PID {
		return nil, account.Options{}, fmt.Errorf("%w: the account's tailscaled is being restarted", ErrState)
	}
	prefs, err := i.lc.GetPrefs(ctx)
	return prefs, p.Options, err
}

func hasExitNode(p *ipn.Prefs) bool {
	return p.ExitNodeID != "" || p.ExitNodeIP.IsValid() || p.AutoExitNode.IsSet()
}

func dnsInfo(c *tailcfg.DNSConfig, o account.Options, p *ipn.Prefs) protocol.DNS {
	d := protocol.DNS{Off: !p.CorpDNS, MagicDNS: c.Proxied, Records: len(c.ExtraRecords)}
	d.Servers = dnsServers(c.Resolvers, &d.Cut)
	for _, domain := range cut(slices.Sorted(maps.Keys(c.Routes)), &d.Cut) {
		servers := dnsServers(c.Routes[domain], &d.Cut)
		d.Routes = append(d.Routes, protocol.DNSRoute{Domain: strings.Trim(domain, "."), Servers: servers})
	}
	d.Search = slices.Clone(cut(c.Domains, &d.Cut))
	// See tsdial.Dialer.lookupOwn (core patch 42) and dnsEnv.
	if o.ProxyDoH != "" {
		d.Proxies, d.DoH = protocol.ProxyDNSDoH, o.ProxyDoH
	} else {
		d.Proxies = protocol.ProxyDNSTailscaled
		d.Backup = strings.Split(cmp.Or(o.DNSServers, defaultDNS), ",")
	}
	return d
}

// cut makes a list short, and then also says so.
func cut[T any](list []T, was *bool) []T {
	if len(list) > maxDNSList {
		*was = true
		return list[:maxDNSList]
	}
	return list
}

func dnsServers(list []*dnstype.Resolver, was *bool) (out []protocol.DNSServer) {
	for _, r := range cut(list, was) {
		if r != nil {
			out = append(out, protocol.DNSServer{Addr: r.Addr, WithExitNode: r.UseWithExitNode})
		}
	}
	return out
}

// DNSQuestion is one that can be asked.
type DNSQuestion struct{ name, typ string }

// ParseDNSQuestion checks a name that the user wrote. Without a type it is A.
func ParseDNSQuestion(name, typ string) (DNSQuestion, error) {
	typ = cmp.Or(strings.ToUpper(typ), "A")
	if !slices.Contains(protocol.DNSTypes, typ) {
		return DNSQuestion{}, fmt.Errorf("the type must be one of %s", strings.Join(protocol.DNSTypes, ", "))
	}
	if strings.ContainsFunc(name, func(r rune) bool { return r > 0x7e }) {
		return DNSQuestion{}, errors.New("a name with other letters than a-z must be written as it is in DNS, such as xn--e1afmkfd.example")
	}
	fqdn, err := dnsname.ToFQDN(name)
	if err != nil {
		return DNSQuestion{}, err
	}
	if fqdn == "." {
		return DNSQuestion{}, errors.New("the name is empty")
	}
	return DNSQuestion{fqdn.WithTrailingDot(), typ}, nil
}

// dnsLeaves says why DNS servers outside of a protected exit node may see a
// name. It does not look at the name: which ones tailscaled knows itself may
// change at any moment. With none of these reasons a name only goes through
// the exit node, or is not asked. See forwarder.forwardWithDestChan: without
// the kill switch, or an exit node, it does not refuse a direct question. With
// both, only these settings allow one.
func dnsLeaves(o account.Options, p *ipn.Prefs) (why []string) {
	switch {
	case !hasExitNode(p):
		return []string{protocol.DNSLeavesNoExit}
	case !o.KillSwitch:
		return []string{protocol.DNSLeavesNoSwitch}
	}
	if directDNSAllowed(o) {
		why = append(why, protocol.DNSLeavesDirect)
	}
	if o.KillSwitchAllow != "" || o.KillSwitchCGNAT || p.ExitNodeAllowLANAccess {
		why = append(why, protocol.DNSLeavesNetworks)
	}
	return why
}

// DNSQuery looks a name up with tailscaled's resolver. This is the same code
// that answers a program which asks 100.100.100.100, with the same servers,
// backup and kill switch, so it is no new way out. If the name may be seen
// outside of a protected exit node, nothing is sent before the user has
// accepted all reasons.
func (i *Instance) DNSQuery(ctx context.Context, q DNSQuestion, accept []string) (a protocol.DNSAnswer, err error) {
	if _, err := i.connectedView(); err != nil {
		return a, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	prefs, options, err := i.inForce(ctx)
	if err != nil {
		return a, err
	}
	why := dnsLeaves(options, prefs)
	if slices.ContainsFunc(why, func(w string) bool { return !slices.Contains(accept, w) }) {
		return protocol.DNSAnswer{Ask: why}, nil
	}
	began := time.Now()
	answer, servers, err := i.lc.QueryDNS(ctx, q.name, q.typ)
	if err != nil {
		return a, err
	}
	took := time.Since(began)
	if a, err = parseDNSAnswer(answer); err != nil {
		return a, err
	}
	a.Servers = dnsServers(servers, &a.Cut)
	a.LatencyMS = float64(took.Microseconds()) / 1000
	a.At = time.Now().Unix()
	return a, nil
}

var dnsCodes = map[dnsmessage.RCode]string{
	dnsmessage.RCodeSuccess:        "NOERROR",
	dnsmessage.RCodeFormatError:    "FORMERR",
	dnsmessage.RCodeServerFailure:  "SERVFAIL",
	dnsmessage.RCodeNameError:      "NXDOMAIN",
	dnsmessage.RCodeNotImplemented: "NOTIMP",
	dnsmessage.RCodeRefused:        "REFUSED",
}

func parseDNSAnswer(b []byte) (a protocol.DNSAnswer, err error) {
	var p dnsmessage.Parser
	h, err := p.Start(b)
	if err == nil {
		err = p.SkipAllQuestions()
	}
	if err != nil {
		return a, fmt.Errorf("the answer cannot be read: %w", err)
	}
	a.Code = cmp.Or(dnsCodes[h.RCode], "RCODE"+strconv.Itoa(int(h.RCode)))
	a.Cut = h.Truncated
	for {
		r, err := p.Answer()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			return a, nil
		}
		if err != nil {
			return protocol.DNSAnswer{}, fmt.Errorf("the answer cannot be read: %w", err)
		}
		if len(a.Records) == maxDNSRecords {
			a.Cut = true
			return a, nil
		}
		typ, known := strings.CutPrefix(r.Header.Type.String(), "Type")
		if !known {
			typ = "TYPE" + typ // its number
		}
		value := strings.ToValidUTF8(dnsValue(r.Body), "?")
		if len(value) > maxDNSValue {
			value, a.Cut = strings.ToValidUTF8(value[:maxDNSValue], ""), true
		}
		name := strings.ToValidUTF8(r.Header.Name.String(), "?")
		a.Records = append(a.Records, protocol.DNSAnswerRecord{Name: name, Type: typ, TTL: r.Header.TTL, Value: value})
	}
}

// dnsValue is what "dig" shows. Anybody can have chosen it.
func dnsValue(body dnsmessage.ResourceBody) string {
	switch r := body.(type) {
	case *dnsmessage.AResource:
		return netip.AddrFrom4(r.A).String()
	case *dnsmessage.AAAAResource:
		return netip.AddrFrom16(r.AAAA).String()
	case *dnsmessage.CNAMEResource:
		return r.CNAME.String()
	case *dnsmessage.NSResource:
		return r.NS.String()
	case *dnsmessage.PTRResource:
		return r.PTR.String()
	case *dnsmessage.MXResource:
		return fmt.Sprintf("%d %s", r.Pref, r.MX)
	case *dnsmessage.SRVResource:
		return fmt.Sprintf("%d %d %d %s", r.Priority, r.Weight, r.Port, r.Target)
	case *dnsmessage.SOAResource:
		return fmt.Sprintf("%s %s %d %d %d %d %d", r.NS, r.MBox, r.Serial, r.Refresh, r.Retry, r.Expire, r.MinTTL)
	case *dnsmessage.TXTResource:
		quoted := make([]string, len(r.TXT))
		for n, text := range r.TXT {
			quoted[n] = strconv.Quote(text)
		}
		return strings.Join(quoted, " ")
	}
	return "(not shown)"
}
