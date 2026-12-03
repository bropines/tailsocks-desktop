package supervisor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/net/netmon"
	"tailscale.com/tailcfg"
)

const (
	// netcheckEvery limits how often tailscaled measures: it lets only one
	// such line in 5 seconds into its log.
	netcheckEvery = 6 * time.Second
	// tailscaled takes about 5 seconds. It may first have to end another
	// report.
	netcheckTimeout = 15 * time.Second

	// With "[v1] " between the words in the code. tailscaled removes it.
	reportPrefix = "netcheck: report: "

	// A packet of the tailnet has at most 1280 bytes. WireGuard adds 32, UDP
	// 8, and IP 20 or 40. On Android it is the same.
	mtuForIPv4 = 1280 + 32 + 8 + 20
	mtuForIPv6 = mtuForIPv4 + 20
)

type netcheckCache struct {
	mu  sync.Mutex // held while tailscaled measures, so that there is only one
	at  time.Time
	pid int
	got protocol.Netcheck
}

var errNoReport = errors.New("tailscaled made no report in time")

// Netcheck makes tailscaled measure its network, and reads what it finds.
//
// The LocalAPI has no netcheck, and the one of the CLI measures in its own
// process, which would go around the account's settings. But tailscaled
// measures regularly by itself: "restun" only makes it do that now, with the
// same sockets, relays and rules. What it finds is only in its log, which the
// LocalAPI passes on with all levels. That needs its features "debug" and
// "logtail", which scripts/build-tags.sh keeps; nothing is uploaded, see
// TS_NO_LOGS_NO_SUPPORT.
func (i *Instance) Netcheck(ctx context.Context) (n protocol.Netcheck, err error) {
	c := &i.netcheck
	c.mu.Lock()
	defer c.mu.Unlock()
	v, err := i.connectedView()
	if err == nil {
		err = ctx.Err() // the layer ended while this waited
	}
	if err != nil {
		return n, err
	}
	if c.pid == v.PID && time.Since(c.at) < netcheckEvery {
		return c.got, nil
	}
	ctx, cancel := context.WithTimeout(ctx, netcheckTimeout)
	defer cancel()
	relays, err := i.lc.CurrentDERPMap(ctx)
	if err != nil {
		return n, err
	}
	n = protocol.Netcheck{Status: protocol.NetcheckNoRelays, At: time.Now().Unix(), Relays: []protocol.NetcheckRelay{}}
	if len(relays.Regions) == 0 {
		return n, nil
	}
	report, err := i.freshReport(ctx)
	if errors.Is(err, errNoReport) {
		n.Status = protocol.NetcheckNoReport
		return n, nil
	}
	if err == nil {
		n, err = parseReport(report, relays)
	}
	if err != nil {
		return n, err
	}
	n.At = time.Now().Unix()
	n.Interface, n.MTU = linkMTU()
	if n.MTU > 0 {
		n.MTUNeeded = mtuForIPv6
		if n.IPv6 != nil && !*n.IPv6 {
			n.MTUNeeded = mtuForIPv4
		}
	}
	c.at, c.pid, c.got = time.Now(), v.PID, n
	return n, nil
}

// freshReport makes tailscaled measure and returns its next report.
func (i *Instance) freshReport(ctx context.Context) (string, error) {
	log, err := i.lc.TailDaemonLogs(ctx)
	if err != nil {
		return "", fmt.Errorf("reading tailscaled's log: %w", err)
	}
	if c, ok := log.(io.Closer); ok {
		defer c.Close()
	}
	report, err := nextReport(log, func() error { return i.lc.DebugAction(ctx, "restun") })
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = errNoReport
	}
	return report, err
}

// nextReport calls ask after the first line, which says that all lines from
// now on will come.
func nextReport(log io.Reader, ask func() error) (string, error) {
	lines := json.NewDecoder(log)
	for first := true; ; first = false {
		var line struct {
			Text string `json:"text"`
		}
		if err := lines.Decode(&line); err != nil {
			return "", fmt.Errorf("reading tailscaled's log: %w", err)
		}
		if first {
			if err := ask(); err != nil {
				return "", err
			}
		} else if report, ok := strings.CutPrefix(line.Text, reportPrefix); ok {
			return strings.TrimSpace(report), nil
		}
	}
}

// parseReport reads what netcheck.Client.logConciseReport writes. It leaves
// out what it does not need to say: "v4" is only there if it is false.
func parseReport(report string, relays *tailcfg.DERPMap) (protocol.Netcheck, error) {
	n := protocol.Netcheck{Status: protocol.NetcheckDone, IPv4: new(true), Relays: []protocol.NetcheckRelay{}}
	latency, home := map[tailcfg.DERPRegionID]float64{}, int64(0)
	for field := range strings.FieldsSeq(report) {
		name, value, _ := strings.Cut(field, "=")
		switch name {
		case "udp":
			n.UDP = knownBool(value)
		case "v4":
			n.IPv4 = knownBool(value)
		case "v6":
			n.IPv6 = knownBool(value)
		case "v6os":
			n.IPv6OS = knownBool(value)
		case "mapvarydest":
			n.HardNAT = knownBool(value)
		case "portmap":
			n.PortMapping = portMapping(value)
		case "v4a":
			n.PublicV4 = addrOf(value)
		case "v6a":
			n.PublicV6 = addrOf(value)
		case "derp":
			home, _ = strconv.ParseInt(value, 10, 64) // 0 is none
		case "derpdist":
			for one := range strings.SplitSeq(value, ",") {
				addLatency(latency, one)
			}
		}
	}
	if n.UDP == nil {
		return protocol.Netcheck{}, errors.New("the report of this tailscaled cannot be read")
	}
	for id, region := range relays.Regions {
		r := protocol.NetcheckRelay{ID: int64(id), Home: int64(id) == home}
		if region != nil {
			r.Code, r.Name = region.RegionCode, region.RegionName
		}
		if ms, ok := latency[id]; ok {
			r.LatencyMS = &ms
		}
		n.Relays = append(n.Relays, r)
	}
	slices.SortFunc(n.Relays, func(a, b protocol.NetcheckRelay) int {
		switch {
		case a.LatencyMS != nil && b.LatencyMS != nil:
			return cmp.Or(cmp.Compare(*a.LatencyMS, *b.LatencyMS), cmp.Compare(a.ID, b.ID))
		case a.LatencyMS != nil:
			return -1
		case b.LatencyMS != nil:
			return 1
		}
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return n, nil
}

func knownBool(s string) *bool {
	if s != "true" && s != "false" {
		return nil
	}
	return new(s == "true")
}

// portMapping reads the letters of the protocols that were found. One that was
// not found has no letter, and "_" is one that was not looked for.
func portMapping(s string) string {
	var found []string
	for _, p := range [][2]string{{"U", "UPnP"}, {"M", "NAT-PMP"}, {"C", "PCP"}} {
		if strings.Contains(s, p[0]) {
			found = append(found, p[1])
		}
	}
	switch {
	case len(found) > 0:
		return strings.Join(found, ", ")
	case s == "":
		return "none"
	}
	return ""
}

func addrOf(s string) string {
	ap, err := netip.ParseAddrPort(s)
	if err != nil {
		return ""
	}
	return ap.Addr().String()
}

// addLatency reads one such as "12v4:34ms". It keeps the better one of IPv4
// and IPv6.
func addLatency(all map[tailcfg.DERPRegionID]float64, s string) {
	region, took, _ := strings.Cut(s, ":")
	number, _, _ := strings.Cut(region, "v")
	id, err := strconv.ParseInt(number, 10, 64)
	if err != nil {
		return
	}
	d, err := time.ParseDuration(took)
	if err != nil {
		return
	}
	ms := float64(d) / float64(time.Millisecond)
	if old, ok := all[tailcfg.DERPRegionID(id)]; !ok || ms < old {
		all[tailcfg.DERPRegionID(id)] = ms
	}
}

// linkMTU looks at the interface with the default route, like tailscaled, and
// sends nothing. What is not known is empty.
func linkMTU() (name string, mtu int) {
	route, err := netmon.DefaultRoute()
	if err != nil || route.InterfaceName == "" {
		return "", 0
	}
	var link *net.Interface
	if route.InterfaceIndex > 0 {
		link, err = net.InterfaceByIndex(route.InterfaceIndex)
	} else {
		link, err = net.InterfaceByName(route.InterfaceName)
	}
	if err != nil || link.MTU <= 0 {
		return "", 0
	}
	return route.InterfaceName, link.MTU
}
