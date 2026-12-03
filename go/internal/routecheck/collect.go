// Package routecheck answers "where does this computer really send traffic and
// DNS". It runs the system's own read-only tools with a time limit, parses what
// they print, and judges it. It sends no packet, changes nothing and needs no
// rights. What a tool does not say is "unknown", with its reason.
//
// The parsers are plain functions of text, so that the real outputs of all
// three systems are tested everywhere (testdata). Only gather runs programs.
package routecheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"tailscale.com/net/tsaddr"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	// All tools together, and one of them.
	total = 12 * time.Second
	// More output than this is not a routing table of a person's computer.
	maxOutput = 4 << 20
	// How many DNS servers are looked up.
	mostResolvers = 4
)

// oneTool is a variable for the test of the time limit.
var oneTool = 4 * time.Second

// What is looked up. Nothing is sent to these. The two addresses of the
// ranges are only inside them, not the addresses of devices.
const (
	public4  = "1.1.1.1"
	public6  = "2606:4700:4700::1111"
	range4   = "100.127.255.254"
	range6   = "fd7a:115c:a1e0::1"
	magicDNS = "100.100.100.100"
	magic6   = "fd7a:115c:a1e0::53"
)

type iface struct {
	name  string
	index int
	flags net.Flags
	addrs []netip.Addr
}

// env is everything that touches the computer, so that a test can replace it.
type env struct {
	goos   string
	run    func(ctx context.Context, name string, args ...string) (string, error)
	read   func(path string) ([]byte, error)
	getenv func(string) string
	// lookPath finds a program of the user's PATH.
	lookPath func(string) (string, error)
	ifaces   func() ([]iface, error)
	// adapters is Windows' DNS servers by adapter, from the doctor.
	adapters func() ([]protocol.SystemDNS, error)
}

// Options are what only the layer knows.
type Options struct {
	// Peer is a Tailscale address of a device of a tailnet, or "". It is
	// looked up too, to see where traffic to the tailnet goes.
	Peer string
}

// Collect never fails: what fails is in Sources. It takes at most some
// seconds.
func Collect(ctx context.Context, o Options) protocol.RouteCheck {
	return collect(ctx, systemEnv(), o)
}

func systemEnv() env {
	return env{
		goos:     runtime.GOOS,
		run:      runTool,
		read:     os.ReadFile,
		getenv:   os.Getenv,
		lookPath: exec.LookPath,
		ifaces:   systemInterfaces,
		adapters: adaptersDNS,
	}
}

// runTool gives the standard output. A tool that fails has its message from the
// standard error in the error, because that says why ("not in table"). A tool
// that prints only to the standard error has failed too.
func runTool(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, oneTool)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	var out, msg limited
	c.Stdout, c.Stderr = &out, &msg
	c.WaitDelay = time.Second
	hideWindow(c)
	err := c.Run()
	// macOS says "not in table" on the standard error, and still exits with 0.
	// A program that says something there and nothing else has failed.
	if err == nil && out.Len() == 0 && strings.TrimSpace(msg.String()) != "" {
		err = errors.New("the program printed nothing")
	}
	if err != nil {
		if text := strings.TrimSpace(msg.String()); text != "" {
			err = fmt.Errorf("%w: %s", err, text)
		}
		if ctx.Err() != nil {
			err = fmt.Errorf("it took more than %v: %w", oneTool, err)
		}
	}
	return out.String(), err
}

// limited keeps only the first maxOutput bytes.
type limited struct{ bytes.Buffer }

func (l *limited) Write(p []byte) (int, error) {
	if room := maxOutput - l.Len(); room < len(p) {
		l.Buffer.Write(p[:max(room, 0)])
	} else {
		l.Buffer.Write(p)
	}
	return len(p), nil
}

func systemInterfaces() ([]iface, error) {
	all, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []iface
	for _, i := range all {
		one := iface{name: i.Name, index: i.Index, flags: i.Flags}
		addrs, e := i.Addrs()
		err = errors.Join(err, e)
		for _, a := range addrs {
			if p, e := netip.ParsePrefix(a.String()); e == nil {
				one.addrs = append(one.addrs, p.Addr())
			}
		}
		out = append(out, one)
	}
	return out, err
}

// sources collects what was read.
type sources []protocol.RouteSource

func (s *sources) ok(name string) {
	*s = append(*s, protocol.RouteSource{Name: name, State: protocol.SourceOK})
}

func (s *sources) failed(name string, err error) {
	*s = append(*s, protocol.RouteSource{Name: name, State: protocol.SourceFailed, Problem: oneLine(err.Error())})
}

func (s *sources) missing(name, why string) {
	*s = append(*s, protocol.RouteSource{Name: name, State: protocol.SourceMissing, Problem: why})
}

// tool runs a program, and notes how it went. ok is false if it failed.
func (e env) tool(ctx context.Context, s *sources, name string, args ...string) (string, bool) {
	out, err := e.run(ctx, name, args...)
	label := strings.Join(append([]string{baseName(name)}, args...), " ")
	if err != nil {
		s.failed(label, err)
		return out, false
	}
	s.ok(label)
	return out, true
}

func baseName(path string) string {
	return path[strings.LastIndexAny(path, `/\`)+1:]
}

// osData is what one system tells.
type osData struct {
	defaults []protocol.RouteHop
	// lookup says where the system sends traffic to addr. It sets State, and
	// Interface and Gateway if there is a way.
	lookup func(ctx context.Context, addr netip.Addr) protocol.RouteHop
	dns    protocol.RouteDNS
	proxy  []protocol.RouteProxy
	rules  []string
}

func collect(parent context.Context, e env, o Options) protocol.RouteCheck {
	ctx, cancel := context.WithTimeout(parent, total)
	defer cancel()
	c := protocol.RouteCheck{OS: e.goos}
	var srcs sources
	ifaces, err := e.ifaces()
	if err != nil {
		srcs.failed("interfaces", err)
	} else {
		srcs.ok("interfaces")
	}
	var d osData
	switch e.goos {
	case "darwin":
		d = e.darwin(ctx, &srcs)
	case "linux":
		d = e.linux(ctx, &srcs)
	case "windows":
		d = e.windows(ctx, &srcs, ifaces)
	default:
		srcs.failed("system", fmt.Errorf("%s is not supported", e.goos))
	}
	known := newInterfaces(e.goos, ifaces)
	c.Tailscale = known.tailscale()
	mark := func(h protocol.RouteHop) protocol.RouteHop {
		h.Tailscale, h.VPN = known.kind(h.Interface)
		return h
	}
	for _, h := range d.defaults {
		c.Routes = append(c.Routes, mark(h))
	}
	probe := func(kind, dest, at string) {
		addr, err := netip.ParseAddr(at)
		if err != nil || d.lookup == nil {
			return
		}
		h := d.lookup(ctx, addr)
		h.Kind, h.Dest = kind, dest
		if dest != at {
			h.Probe = at
		}
		c.Routes = append(c.Routes, mark(h))
	}
	probe(protocol.RouteKindPublic, public4, public4)
	probe(protocol.RouteKindPublic, public6, public6)
	probe(protocol.RouteKindRange, tsaddr.CGNATRange().String(), range4)
	probe(protocol.RouteKindRange, tsaddr.TailscaleULARange().String(), range6)
	if o.Peer != "" {
		probe(protocol.RouteKindPeer, o.Peer, o.Peer)
	}
	probe(protocol.RouteKindMagicDNS, magicDNS, magicDNS)
	probed := 0
	for _, r := range d.dns.Resolvers {
		addr, err := netip.ParseAddr(r.Address)
		if err != nil || addr.IsLoopback() || addr.Zone() != "" || probed == mostResolvers {
			continue
		}
		if slices.ContainsFunc(c.Routes, func(h protocol.RouteHop) bool {
			return h.Kind == protocol.RouteKindResolver && h.Dest == r.Address
		}) {
			continue
		}
		probe(protocol.RouteKindResolver, r.Address, r.Address)
		probed++
	}
	if hasProblem(c.Routes) {
		srcs = append(srcs, protocol.RouteSource{Name: "route lookup", State: protocol.SourceFailed, Problem: firstProblem(c.Routes)})
	}
	c.DNS = d.dns
	c.DNS.MagicDNS = magicState(c.DNS)
	c.Proxy, c.Rules, c.Sources = d.proxy, d.rules, srcs
	c.Verdicts = Judge(c)
	return normalize(c)
}

func hasProblem(hops []protocol.RouteHop) bool { return firstProblem(hops) != "" }

func firstProblem(hops []protocol.RouteHop) string {
	for _, h := range hops {
		if h.State == protocol.HopUnknown {
			return h.Problem
		}
	}
	return ""
}

// magicState needs a DNS that was read. Without servers and with a problem it
// is not known, and never "no".
func magicState(d protocol.RouteDNS) string {
	is := func(s string) bool { return s == magicDNS || s == magic6 }
	for _, r := range d.Resolvers {
		if is(r.Address) {
			return protocol.MagicDefault
		}
	}
	for _, r := range d.Rules {
		if slices.ContainsFunc(r.Servers, is) {
			return protocol.MagicSplit
		}
	}
	if d.Problem != "" {
		return protocol.MagicUnknown
	}
	return protocol.MagicNo
}

// normalize makes the lists that JSON must not show as null.
func normalize(c protocol.RouteCheck) protocol.RouteCheck {
	c.Routes, c.Tailscale, c.Proxy = nonNil(c.Routes), nonNil(c.Tailscale), nonNil(c.Proxy)
	c.Verdicts, c.Sources = nonNil(c.Verdicts), nonNil(c.Sources)
	c.DNS.Resolvers, c.DNS.Rules, c.DNS.Search = nonNil(c.DNS.Resolvers), nonNil(c.DNS.Rules), nonNil(c.DNS.Search)
	for i := range c.DNS.Rules {
		c.DNS.Rules[i].Servers = nonNil(c.DNS.Rules[i].Servers)
	}
	return c
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
