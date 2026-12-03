#!/usr/bin/env python3
"""Break one protection at a time and see its test fail.

    scripts/break-tests.py [NAME...]    all, or those whose name contains NAME

Nothing in the tree changes: `go test -overlay` takes each broken file from a
temporary folder. Needs build/ts-src (scripts/build-daemon.sh). Run it with
nothing else running.

A break counts as caught only if
 - the tests pass without it, and really ran,
 - the text that it replaces is there exactly once,
 - it compiles, and every named test fails with it.
"""
import json
import os
import re
import subprocess
import sys
import tempfile

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
# In a worktree the first one is a link, and with it the overlay would not
# match: every break there would look missed.
CORE, LAYER = os.path.realpath(os.path.join(REPO, "build", "ts-src")), os.path.join(REPO, "go")
TAGS = re.search(r"^TS_TAGS=(\S+)", open(os.path.join(REPO, "scripts", "build-tags.sh")).read(), re.M).group(1)

# Name, module, package, file in it, [(old, new)...], the tests that must fail.
BREAKS = [
    # Connections from the tailnet that are already open.
    ("flows: no second look", CORE, "wgengine/netstack", "tailsocks_flows.go",
     [("if !f.allow(proto, port) {", "if false && !f.allow(proto, port) {")],
     ["TestForwardedFlows", "TestEndClosedTCPFlows"]),
    ("flows: nothing ends", CORE, "wgengine/netstack", "tailsocks_flows.go",
     [("\t\t\t\tflow.end()\n", "")],
     ["TestForwardedFlows", "TestEndClosedTCPFlows", "TestEndClosedUDPFlows"]),
    ("flows: everything ends", CORE, "wgengine/netstack", "tailsocks_flows.go",
     [("if closed(flow.proto, flow.port) {", "if closed(flow.proto, flow.port) || true {")],
     ["TestForwardedFlows", "TestEndClosedTCPFlows", "TestEndClosedUDPFlows"]),
    ("udp: a flow ends twice", CORE, "wgengine/netstack", "udp_idle.go",
     [("if !was {", "if !was || true {"), ("if !ended {", "if !ended || true {")],
     ["TestAfterIdle"]),

    # The policy of the ports.
    ("policy: relays stay", CORE, "cmd/tailscaled", "desktop_reach.go",
     [("proto == ipproto.UDP && err == nil && relays[port]", "proto == ipproto.UDP && err == nil && relays[port] && false")],
     ["TestUDPRelaysForPeers"]),
    ("policy: relays are open", CORE, "cmd/tailscaled", "udp_relays.go",
     [('if strings.HasSuffix(f.Name(), "."+number) &&', 'if false && strings.HasSuffix(f.Name(), "."+number) &&')],
     ["TestUDPRelays", "TestUDPRelaysForPeers"]),
    ("policy: open when it cannot be read", CORE, "cmd/tailscaled", "desktop_reach.go",
     [("return &reachPolicy{strict: true, failsafe: err.Error()}", "return &reachPolicy{failsafe: err.Error()}")],
     ["TestDesktopReach"]),
    ("policy: trusts a time to come", CORE, "cmd/tailscaled", "fresh.go",
     [("age >= 0 && ", "")],
     ["TestFresh", "TestClosingWithTheClockSetBack"]),
    ("policy: many reads at once", CORE, "cmd/tailscaled", "android_loopback.go",
     [("\ta.reading.Lock()\n\tdefer a.reading.Unlock()\n\tif fresh(", "\tif fresh(")],
     ["TestDesktopReachAge"]),

    # The log, Taildrop, the logout.
    ("log: passwords stay", CORE, "logpolicy", "tailsocks_log.go",
     [("\tout := b\n\tfor _, re := range passwordsInLog {", "\tout := b\n\tfor _, re := range passwordsInLog[:0] {")],
     ["TestOwnLogPasswords"]),
    ("taildrop: a taken file is an error", CORE, "feature/taildrop", "fileops_fs.go",
     [("if os.IsNotExist(err) {\n\t\t\t\t// TailSocks", "if false && os.IsNotExist(err) {\n\t\t\t\t// TailSocks")],
     ["TestRenameWhileTheFileIsTaken"]),
    ("logout: the core loads the saved map", CORE, "ipn/ipnlocal", "local.go",
     [('if !loggedOut && envknob.BoolDefaultTrue("TS_USE_CACHED_NETMAP") {',
       'if envknob.BoolDefaultTrue("TS_USE_CACHED_NETMAP") {')],
     ["TestLoggedOutWithCachedNetMap"]),

    # TUN: tailscaled's own connections stay in the tunnel (patch 88).
    ("tunnel: off", CORE, "net/tsdial", "tsdial.go",
     [("if d.tunnelOnly() && d.ExitGuard.isRouted(ipp.Addr()) {", "if false && d.tunnelOnly() && d.ExitGuard.isRouted(ipp.Addr()) {")],
     ["TestTunnelOnly"]),
    ("tunnel: no source address", CORE, "net/tsdial", "tunnel_only.go",
     [("\tnd.LocalAddr = localAddr(network, src)\n", "")],
     ["TestTunnelDialer"]),
    ("tunnel: no second look at the interface", CORE, "net/tsdial", "tunnel_only.go",
     [("if err != nil || now.index != t.index || !slices.Contains(now.addrs, src) {",
       "if (err != nil || now.index != t.index || !slices.Contains(now.addrs, src)) && false {")],
     ["TestTunnelDialer"]),
    ("tunnel: earlier connections go on", CORE, "net/tsdial", "tunnel_only.go",
     [("\t\treturn dc.g.Enforcing()\n", "\t\treturn false\n")],
     ["TestTunnelOnlyEndsEarlierConnections"]),
    ("tunnel: own addresses are not known", CORE, "net/tsdial", "tunnel_only.go",
     [('\tif err != nil {\n\t\treturn nil, fmt.Errorf("%w: this computer\'s addresses',
       '\tif err != nil && false {\n\t\treturn nil, fmt.Errorf("%w: this computer\'s addresses')],
     ["TestTunnelOnlyOwnUnknown"]),

    # Patches 90 to 95.
    ("log: the proxy's address with its password", CORE, "net/tshttpproxy", "tshttpproxy.go",
     [('for URL: %q", proxyurl.ForLog(ret), req', 'for URL: %q", ret.String(), req')],
     ["TestLogProxyURL"]),
    ("exit node: a device without details", CORE, "ipn/ipnlocal", "local.go",
     [("\tif !p.Hostinfo().Valid() {", "\tif false && !p.Hostinfo().Valid() {")],
     ["TestExitNodeDNSWithoutHostinfo"]),
    ("exit node: direct dials before its route", CORE, "net/tsdial", "tsdial.go",
     [("func (d *Dialer) routesIntoTUN(ip netip.Addr) bool {\n",
       "func (d *Dialer) routesIntoTUN(ip netip.Addr) bool {\n\tif true {\n\t\treturn true\n\t}\n")],
     ["TestExitGuardBeforeTheSystemsRoutes"]),
    ("taildrop: the check never gives up", CORE, "net/senderwatch", "senderwatch.go",
     [("ep.SetSockOptInt(tcpip.KeepaliveCountOption, l.Probes)", "ep.SetSockOptInt(tcpip.KeepaliveCountOption, l.Probes+1000)")],
     ["TestWatchSenderOnlyWhileReceiving"]),
    ("control: its last address without the block", CORE, "net/controladdr", "controladdr.go",
     [("lower(host) != s.host || a.ended() || !Blocked() {", "lower(host) != s.host || a.ended() {")],
     ["TestRemember"]),
    ("control: remembers a proxy's address", CORE, "net/controladdr", "controladdr.go",
     [("|| !slices.Contains(s.resolved, r.Address) {", "|| false && !slices.Contains(s.resolved, r.Address) {")],
     ["TestRemember"]),
    ("control: an unknown block is a block", CORE, "cmd/tailscaled", "control_address.go",
     [('return resp.Status.Block == "on", nil', 'return resp.Status.Block != "off", nil')],
     ["TestServiceBlocks"]),
    ("control: another server at its address", CORE, "control/controlclient", "tailsocks_control_lookup.go",
     [("err = try.CheckKey(keys.PublicKey)", "err = nil")],
     ["TestControlAddress"]),
    ("control: a logout keeps its address", CORE, "ipn/ipnlocal", "local.go",
     [("\tdefer b.forgetControlAddress(profile.ID(), controlAddress)\n", "\t_ = controlAddress\n")],
     ["TestControlAddressOfProfile"]),

    # The layer: ports.
    ("ports: another account's", LAYER, "internal/account", "ports.go",
     [("if o.ID != a.ID && (c.port ==", "if false && o.ID != a.ID && (c.port ==")],
     ["TestCheckPorts"]),
    ("ports: those of removed accounts", LAYER, "internal/account", "ports.go",
     [("if old.Port != c.port || old.Account == a.ID {", "if true || old.Port != c.port || old.Account == a.ID {")],
     ["TestCheckPorts"]),
    ("ports: from the system's own range", LAYER, "internal/account", "ports.go",
     [("\t\tport := firstAutoPort + n\n", "\t\tport := 49152 + n\n")],
     ["TestAutoPortRange", "TestPortsOfANewAccount"]),
    ("ports: the same order each time", LAYER, "internal/account", "ports.go",
     [("range rand.Perm(", "range rand.New(rand.NewPCG(1, 2)).Perm(")],
     ["TestAutoPortRange"]),
    ("ports: well-known ones", LAYER, "internal/account", "ports.go",
     [("taken[port] || slices.Contains(knownPorts, port)", "taken[port]")],
     ["TestAutoPortRange"]),
    ("ports: one that an account has", LAYER, "internal/account", "ports.go",
     [("taken[port] || slices.Contains(knownPorts, port)", "slices.Contains(knownPorts, port)")],
     ["TestAutoPortRange"]),
    ("ports: one where something listens", LAYER, "internal/account", "ports.go",
     [("if why = tryPort(port); why == nil {", "if why = nil; why == nil {")],
     ["TestOnlyFreePorts"]),
    ("ports: one where something listens at ::1", LAYER, "internal/account", "ports.go",
     [("otherErr == nil {", "otherErr == nil && false {")],
     ["TestOnlyFreePorts"]),
    ("ports: a new account takes a busy one", LAYER, "internal/account", "account.go",
     [("a.SocksPort, err = freePort(taken, busy)", "a.SocksPort, err = freePort(taken, func(int) error { return nil })")],
     ["TestPortsOfANewAccount"]),
    ("ports: no wait for the policies", LAYER, "internal/supervisor", "reach.go",
     [("\t\ttime.Sleep(wait) // nothing", "\t\t_ = wait // nothing")],
     ["TestSetPortsOrder", "TestUpdateReach"]),
    ("ports: a new layer does not wait", LAYER, "internal/supervisor", "reach.go",
     [("if c.reachChanged.IsZero() {", "if false && c.reachChanged.IsZero() {")],
     ["TestUpdateReach"]),
    ("ports: strict mode names none", LAYER, "internal/supervisor", "reach.go",
     [("\tfor _, p := range ports {\n\t\tif p == own.SocksPort", "\tfor _, p := range ports {\n\t\tif own.Settings.Strict || p == own.SocksPort")],
     ["TestReachPolicy"]),
    ("ports: a daemon without a record", LAYER, "internal/supervisor", "closedports.go",
     [("func (i *Instance) unrecorded() error {\n", "func (i *Instance) unrecorded() error {\n\tif true {\n\t\treturn nil\n\t}\n")],
     ["TestDaemonWithoutARecord"]),

    # The layer: which process runs. The breaks of proc_linux.go and find need
    # Linux, see TestLinuxBoot and TestOldRecord.
    ("process: the same after a boot", LAYER, "internal/proc", "proc.go",
     [('bootErr == nil && boot != "" && id.Boot', 'false && bootErr == nil && boot != "" && id.Boot')],
     ["TestStopAfterABoot", "TestAliveAs"]),
    ("process: an unknown boot is the same", LAYER, "internal/proc", "proc.go",
     [("\tif bootErr != nil {\n", "\tif false && bootErr != nil {\n")],
     ["TestStopAfterABoot"]),
    ("process: an old record is of this boot", LAYER, "internal/proc", "proc.go",
     [('if boot != "" && id.Boot == "" {', 'if false && boot != "" && id.Boot == "" {')],
     ["TestStopAfterABoot", "TestAliveAs"]),
    ("process: an unknown boot is recorded", LAYER, "internal/proc", "proc.go",
     [("\treturn ID{pid, s, boot}, err\n", "\t_ = err\n\treturn ID{pid, s, boot}, nil\n")],
     ["TestStopAfterABoot"]),
    ("process: another format of the record", LAYER, "internal/proc", "proc.go",
     [('`json:"boot,omitempty"`', '`json:"started_boot,omitempty"`')],
     ["TestRecord"]),
    ("process: it ended while its arguments were read", LAYER, "internal/proc", "proc.go",
     [("err == nil && now.Started != id.Started", "false && now.Started != id.Started")],
     ["TestAliveAs"]),
    ("process: whatever has the number is ours", LAYER, "internal/proc", "proc.go",
     [("if !ours(args) {", "if false && !ours(args) {")],
     ["TestAliveAs"]),
    ("process: unknown arguments are another's", LAYER, "internal/proc", "proc.go",
     [("if argsErr != nil {", "if false && argsErr != nil {")],
     ["TestAliveAs"]),
    ("process: an empty boot ID", LAYER, "internal/proc", "procfs.go",
     [('if id == "" {', 'if false && id == "" {')],
     ["TestProcFS"]),
    ("process: empty arguments", LAYER, "internal/proc", "procfs.go",
     [("if len(b) == 0 {", "if false && len(b) == 0 {")],
     ["TestProcFS"]),
    ("process: another program in the account's folder", LAYER, "internal/supervisor", "supervisor.go",
     [("return ok && strings.Contains(dir, i.acc.ID)", "_ = ok\n\t\treturn strings.Contains(dir, i.acc.ID)")],
     ["TestIsDaemon"]),
    ("process: another account's", LAYER, "internal/supervisor", "supervisor.go",
     [("return ok && strings.Contains(dir, i.acc.ID)", "_ = dir\n\t\treturn ok")],
     ["TestIsDaemon"]),

    # The layer: the logout and TUN.
    ("logout: also a login with its link out", LAYER, "internal/supervisor", "logout.go",
     [('loggedOut && authURL == "" && (', 'loggedOut && (')],
     ["TestLogoutCutShort"]),
    ("logout: also who is only disconnected", LAYER, "internal/supervisor", "logout.go",
     [('haveKey && loggedOut && authURL', 'haveKey && authURL')],
     ["TestLogoutCutShort"]),
    ("tun: without the preview switch", LAYER, "internal/server", "tun.go",
     [("\tif !tunPreview(environ) {\n", "\tif false && !tunPreview(environ) {\n")],
     ["TestTUNGate"]),

    # TUN's block, on models: no real filter is touched.
    ("windows: the tunnel's filter comes too late", LAYER, "internal/wfpblock", "rules.go",
     [("weightStray  = 16", "weightStray  = 2")],
     ["TestWhatGetsOut"]),
    ("macos: the tunnel's address gets out", LAYER, "internal/tunmac", "pf.go",
     [('"block drop out quick %s from (%s) to any"', '"pass out quick %s from (%s) to any"')],
     ["TestRules"]),

    # The lookup in the network's DNS (patch 96): the service, on models.
    ("lookup: with the setting off", LAYER, "internal/tunservice", "lookup.go",
     [("if !w.ControlLookup {", "if false && !w.ControlLookup {")],
     ["TestLookupIsOff"]),
    ("lookup: without the block", LAYER, "internal/tunservice", "lookup.go",
     [("func (s *Service) lookupBlocked(w wanted) error {\n", "func (s *Service) lookupBlocked(w wanted) error {\n\tif true {\n\t\treturn nil\n\t}\n")],
     ["TestLookupOnlyWithTheBlock"]),
    ("lookup: any profile", LAYER, "internal/tunservice", "lookup.go",
     [("if !profileRE.MatchString(profile) {", "if false && !profileRE.MatchString(profile) {")],
     ["TestWhoMayLookUp"]),
    ("lookup: no limit", LAYER, "internal/tunservice", "lookup.go",
     [("Sub(now); wait > 0 {", "Sub(now); wait > 0 && false {")],
     ["TestLookup", "TestCrashDuringALookup"]),
    ("lookup: its time is not saved", LAYER, "internal/tunservice", "lookup.go",
     [("if err := writeJSON(s.lookupFile(), lookedUp{At: now}); err != nil {", "if err := error(nil); err != nil {")],
     ["TestLookup", "TestCrashDuringALookup"]),
    ("lookup: the answer counts though it stays open", LAYER, "internal/tunservice", "lookup.go",
     [("\tcase err != nil:\n\t\treturn nil, err\n\tcase ctx.Err() != nil:", "\tcase err != nil && false:\n\t\treturn nil, err\n\tcase ctx.Err() != nil:")],
     ["TestLookupFails", "TestLookupCannotBeClosed"]),
    ("lookup: the block comes back after off", LAYER, "internal/tunservice", "lookup.go",
     [("if st.Block == BlockOn {", "if st.Block != BlockOff {")],
     ["TestLookupCannotBeClosed"]),
    ("lookup: it goes on after a change", LAYER, "internal/tunservice", "block.go",
     [("if p != s.speaker || w != s.spoken {", "if false && (p != s.speaker || w != s.spoken) {")],
     ["TestWhatEndsALookup"]),
    ("lookup: a record without a key", LAYER, "internal/tunservice", "lookup.go",
     [("!keyRE.MatchString(r.Key) || ", "")],
     ["TestControlRecord"]),
    ("lookup: the status does not say when", LAYER, "internal/tunservice", "lookup.go",
     [("s.status.LookupAfter = t.Add(", "_ = t.Add(")],
     ["TestLookup", "TestLookupFails", "TestLookupTime"]),
    ("lookup: it goes on without tailscaled", LAYER, "internal/tunservice", "server.go",
     [("\t\t\tc.Read(make([]byte, 1))\n\t\t\tcancel()\n", "\t\t\tc.Read(make([]byte, 1))\n")],
     ["TestLookupWithoutClient"]),
    ("lookup: a slow one ends like a request that does not arrive", LAYER, "internal/tunservice", "server.go",
     [("\t\tc.SetReadDeadline(time.Time{})\n", "")],
     ["TestLookupWithoutClient"]),
    ("lookup: the note stays for a new owner", LAYER, "internal/tunservice", "service.go",
     [("if !s.shown.sameOwner(s.want) {", "if false && !s.shown.sameOwner(s.want) {")],
     ["TestLookupNoteOfOwner"]),
    ("lookup: a late note for a new owner", LAYER, "internal/tunservice", "lookup.go",
     [("if s.shown.sameOwner(w) {", "if true || s.shown.sameOwner(w) {")],
     ["TestLookupNoteOfOwner"]),

    # Its program, the choice of the DNS server, and the answers.
    ("lookup: any ID", LAYER, "internal/netask", "dns.go",
     [("!h.Response || h.ID != id || ", "!h.Response || ")],
     ["TestNotOurs"]),
    ("lookup: any name", LAYER, "internal/netask", "dns.go",
     [("!strings.EqualFold(qs[0].Name.String(), name) ||", "false ||")],
     ["TestNotOurs"]),
    ("lookup: any address", LAYER, "internal/netask", "netask.go",
     [("{ return ordinary(a) && !a.IsLinkLocalUnicast() }", "{ return a.IsValid() }")],
     ["TestUsable", "TestParse", "TestParseAnswer"]),
    ("lookup: a server behind the tunnel", LAYER, "internal/netask", "choose.go",
     [("!slices.ContainsFunc(behind, in) &&", "(true || !slices.ContainsFunc(behind, in)) &&")],
     ["TestFind"]),
    ("lookup: any of two networks", LAYER, "internal/netask", "choose.go",
     [("case r.Metric == best.Metric && r.Index != best.Index:", "case false && r.Metric == best.Metric && r.Index != best.Index:")],
     ["TestChoose"]),

    # Its exception on Windows.
    ("lookup: any user", LAYER, "internal/wfpblock", "lookup.go",
     [("{Field: User, SDDL: LookupUser}, ", "")],
     ["TestOnlyTheLookupGetsOut"]),
    ("lookup: any adapter", LAYER, "internal/wfpblock", "lookup.go",
     [("{Field: Interface, LUID: luid},", "")],
     ["TestOnlyTheLookupGetsOut"]),
    ("lookup: filters that stay are not looked for", LAYER, "internal/wfpblock", "lookup.go",
     [("if there, err := e.HasFilter(id); err != nil || there {", "if there, err := e.HasFilter(id); false && (err != nil || there) {"),
      ("if err := deleteLookup(e); err != nil {", "if err := deleteLookup(e); false && err != nil {")],
     ["TestLookupFails"]),
    ("lookup: a wrong length of the user's descriptor", LAYER, "internal/wfpblock", "native.go",
     [("&fwpBlob{uint32(len(b)), &b[0]}", "&fwpBlob{uint32(len(b)) + 20, &b[0]}")],
     ["TestNativeFilter"]),
    ("lookup: its session stays open", LAYER, "internal/wfpblock", "lookup.go",
     [("if err := b.closeSession(); err != nil {\n\t\tb.Logf", "if err := error(nil); err != nil {\n\t\tb.Logf")],
     ["TestBlockEndsLookup"]),
    ("lookup: a leftover counts as the block", LAYER, "internal/tunwin", "system.go",
     [("return state.On() && (s.looking || !state.Lookup), false, nil", "return state.On(), false, nil")],
     ["TestLookup"]),

    # tailscaled: the order, who gets an address, and the key (patch 96).
    ("lookup: before the last address", CORE, "net/controladdr", "lookup.go",
     [(" || len(found) == 0 && !a.may {", " {"),
      ("may := since(s.failedAt, failureFor+time.Minute) && profile", "may := profile")],
     ["TestLookupOrder"]),
    ("lookup: after a cancelled attempt", CORE, "net/controladdr", "lookup.go",
     [("if a == nil || errors.Is(ctx.Err(), context.Canceled) {", "if a == nil {")],
     ["TestLookupOrder"]),
    ("lookup: an old failure counts", CORE, "net/controladdr", "lookup.go",
     [("may: since(s.failedAt, failureFor) &&", "may: !s.failedAt.IsZero() &&")],
     ["TestLookupOrder"]),
    ("lookup: a failure counts twice", CORE, "net/controladdr", "lookup.go",
     [("if len(found) == 0 && may {", "if false && len(found) == 0 && may {")],
     ["TestLookupOrder", "TestLookupsAtOnce"]),
    ("lookup: a failure counts in the next network", CORE, "net/controladdr", "lookup.go",
     [("\tdefer s.mu.Unlock()\n\ts.beginAnew()\n}", "\tdefer s.mu.Unlock()\n}")],
     ["TestLookupOrder", "TestLookupAnswer"]),
    ("lookup: a change of the network is not noticed", CORE, "ipn/ipnlocal", "local.go",
     [("\tb.controlAddressLinkChangeLocked(delta) // TailSocks desktop\n", "")],
     ["TestControlLookupLinkChange"]),
    ("lookup: a refusal leaves a port without an address", CORE, "net/controladdr", "lookup.go",
     [("if ips := a.network(); len(ips) > 0 {\n\t\t\treturn ips\n\t\t}",
       "if ips := a.network(); len(ips) > 0 || a.may {\n\t\t\treturn ips\n\t\t}")],
     ["TestLookupsAtOnce", "TestLookupIsOff"]),
    ("lookup: an address for one that has ended", CORE, "net/controladdr", "controladdr.go",
     [("|| a.ended() || !Blocked() {", "|| !Blocked() {"),
      ("if s.last != r || a.ended() {", "if s.last != r {")],
     ["TestLookupsAtOnce", "TestEndedAttempt"]),
    ("lookup: the question goes on after a change", CORE, "net/controladdr", "lookup.go",
     [("if s.stopAsking != nil {", "if false && s.stopAsking != nil {")],
     ["TestLookupStops"]),
    ("lookup: also if the status says no", CORE, "net/controladdr", "lookup.go",
     [("return on && (ready || len(found) > 0)", "return true || on && (ready || len(found) > 0)")],
     ["TestLookupIsOff"]),
    ("lookup: one more request with the setting off", CORE, "net/controladdr", "lookup.go",
     [("if !allowed() || !Blocked() || !allowed() {", "if !Blocked() || !allowed() {")],
     ["TestLookupIsOff"]),
    ("lookup: the setting is not read", CORE, "cmd/tailscaled", "control_lookup.go",
     [("if s == nil || !s.On {", "if s == nil {")],
     ["TestAskControlLookup"]),
    ("lookup: an address for everything", CORE, "net/controladdr", "lookup.go",
     [("a, _ := ctx.Value(attemptKey{}).(*Attempt)\n", "a, _ := ctx.Value(attemptKey{}).(*Attempt)\n\tif a == nil {\n\t\ta = s.Try()\n\t}\n")],
     ["TestOnlyAttempts"]),
    ("lookup: a ping uses the key's connection", CORE, "control/controlclient", "tailsocks_control_lookup.go",
     [("httpc.Transport = tr\n", "httpc.Transport = c.httpc.Transport\n")],
     ["TestControlLookup"]),
    ("lookup: any key after another lookup", CORE, "net/controladdr", "lookup.go",
     [("case from == networkDNS && !same:", "case false && from == networkDNS && !same:"),
      ("case from == lastAddress && !same:", "case false && from == lastAddress && !same:")],
     ["TestLookupKey"]),
    ("lookup: any key", CORE, "net/controladdr", "lookup.go",
     [("|| s.last.valid(s.url) && serverKey == s.last.Key {", "|| true {")],
     ["TestLookupKey"]),
    ("lookup: another server's answer", CORE, "net/controladdr", "lookup.go",
     [("case url != s.url:", "case false && url != s.url:")],
     ["TestLookupAnswer"]),
    ("lookup: before the ordinary ways", CORE, "net/dnscache", "dnscache.go",
     [("\tch := r.sf.DoChanContext(ctx, host,", "\tif r.LastAddress != nil {\n\t\tif ips := r.LastAddress.Candidates(ctx, host); len(ips) > 0 {\n\t\t\treturn pickStaticIPs(ips)\n\t\t}\n\t}\n\tch := r.sf.DoChanContext(ctx, host,")],
     ["TestCandidates"]),
    ("lookup: a failed key does not count", CORE, "control/controlclient", "tailsocks_control_lookup.go",
     [("\t\ttry.Failed(ctx)\n", "")],
     ["TestControlLookup"]),

    # A new tailscaled that has lost the exit node, and a deleted group.
    ("exit lost: a new tailscaled is believed", LAYER, "internal/tunservice", "block.go",
     [("case !selected && !old.None && old.By != s.speaker:", "case false && !selected && !old.None && old.By != s.speaker:")],
     ["TestExitNodeLost"]),
    ("exit lost: the same tailscaled is not believed", LAYER, "internal/tunservice", "block.go",
     [("case !selected && !old.None && old.By != s.speaker:", "case !selected && !old.None:")],
     ["TestExitNodeLost", "TestExitNode"]),
    ("exit lost: no warning", LAYER, "internal/tunservice", "service.go",
     [("join(join(s.guard(w), s.exitLost(w)), clients)", "join(s.guard(w), clients)")],
     ["TestExitNodeLost"]),
    ("exit lost: no code", LAYER, "internal/tunservice", "service.go",
     [("code = WarningExitLost", 'code = ""')],
     ["TestExitNodeLost"]),
    ("block ended: its code is gone after the next attempt", LAYER, "internal/tunservice", "block.go",
     [(" || level != levelOff && err != nil && st.BlockCode == BlockOtherProgram {", " {\n\t\t_ = st")],
     ["TestExitNodeLooksAtTheBlock"]),
    ("block ended: rules of another program have no code", LAYER, "internal/tunmac", "pf.go",
     [("of %w come before ours", "of %v come before ours")],
     ["TestStatusSaysWhatIsNotKnown"]),
    ("exit lost: off keeps the old choice", LAYER, "internal/tunservice", "service.go",
     [("if ferr := s.forgetExit(); ferr != nil {\n\t\t// Then", "if ferr := error(nil); ferr != nil {\n\t\t// Then")],
     ["TestExitNodeLost"]),
    ("exit not recorded: asking again is enough", LAYER, "internal/tunservice", "block.go",
     [("if next == s.saved {", "if next == old {")],
     ["TestExitNodeNotRecorded"]),
    ("stop: the listeners are closed one after another", LAYER, "internal/tunservice", "server.go",
     [("\t\t\tgo func() {\n\t\t\t\tif err := ln.Close()", "\t\t\tfunc() {\n\t\t\t\tif err := ln.Close()")],
     ["TestServeUntil"]),
    ("stop: it waits for a listener that never closes", LAYER, "internal/tunservice", "server.go",
     [("case <-time.After(serveGrace):", "case <-time.After(1000 * time.Hour):")],
     ["TestServeUntil"]),
    ("pipe: one Close is enough", CORE, "safesocket", "tailsocks_close_pipe.go",
     [("for range closePipeTries {", "for range 1 {")],
     ["TestClosePipeListener"]),
    ("reach: with TUN all ports count as closed", CORE, "cmd/tailscaled", "desktop_reach.go",
     [("\tif netstackOnly {\n", "\tif netstackOnly || true {\n")],
     ["TestReachForMode"]),
    ("health: a login that is kept counts as lost", LAYER, "internal/supervisor", "diagnostics.go",
     [("if n < 0 || state != ipn.Running.String() {", "if true || n < 0 || state != ipn.Running.String() {")],
     ["TestConfirmLogin"]),
    ("health: a login that is needed counts as kept", LAYER, "internal/supervisor", "diagnostics.go",
     [("if n < 0 || state != ipn.Running.String() {", "if n < 0 || state != ipn.Running.String() && false {")],
     ["TestConfirmLogin"]),
    ("tun node: a tailscaled that just starts is given up", LAYER, "internal/server", "tunnode.go",
     [("if err == nil || !time.Now().Before(end) {", "if true || err == nil || !time.Now().Before(end) {")],
     ["TestTUNNodeWaitsForTailscaled"]),
    ("group gone: any empty answer frees it", LAYER, "internal/tunmac", "system.go",
     [('return err == nil && slices.Contains(strings.Split(out, "\\n"), "gid: 0")', 'return true || err == nil && slices.Contains(strings.Split(out, "\\n"), "gid: 0")')],
     ["TestGroupGone"]),
    ("pf: a skipped interface is not seen", LAYER, "internal/tunmac", "pf.go",
     [("st.Before = append(st.Before, skipped...)", "_ = skipped")],
     ["TestOtherPrograms"]),

    ("exit node: the automatic choice turns the chosen one off", LAYER, "internal/server", "../supervisor/nodes.go",
     [("	mp.ExitNodeIPSet = true\n", "	mp.ExitNodeIPSet, mp.AutoExitNodeSet = true, true\n")],
     ["TestExitNodeAfterTheAutomaticOne"]),

    # A client that does not read what the layer sends.
    ("client: it may keep the layer waiting for ever", LAYER, "internal/server", "server.go",
     [("\t\tc.c.SetWriteDeadline(time.Now().Add(writeTimeout))\n", "")],
     ["TestClientThatDoesNotRead"]),
    ("client: a slow one is dropped too soon", LAYER, "internal/server", "server.go",
     [("writeTimeout = 10 * time.Second", "writeTimeout = time.Second")],
     ["TestClientThatDoesNotRead"]),

    # TUN's own tailscaled. With these only a fake one is asked: a real one
    # could contact Tailscale.
    ("tun node: the official client's token", LAYER, "internal/server", "tunnode.go",
     [("\t\tOmitAuth:      true,\n", "")],
     ["TestTUNNodeSocket"]),
    ("tun node: the real one of another service", LAYER, "internal/server", "tunnode.go",
     [("\treturn noTUNNode{}\n}\n", "\treturn tunHost{}\n}\n")],
     ["TestTUNNodeSocket"]),
    ("tun node: another user's", LAYER, "internal/server", "tunnode.go",
     [("\tcase protocol.TUNOwnerYou:\n", "\tcase protocol.TUNOwnerYou, protocol.TUNOwnerOther, protocol.TUNOwnerUnknown:\n"),
      ("\tcase protocol.TUNOwnerOther:\n\t\treturn tunError(protocol.CodeTUNNotOwner, \"TUN belongs to user %s, and only the owner may use its account\", resp.Status.Owner)\n", "")],
     ["TestTUNNodeOwner"]),
    ("tun node: while TUN does not run", LAYER, "internal/server", "tunnode.go",
     [("if resp.Status.State != tunservice.StateRunning {", "if false && resp.Status.State != tunservice.StateRunning {")],
     ["TestTUNNodeOwner"]),
    ("tun login: no server is Tailscale's", LAYER, "internal/server", "tunnode.go",
     [('if p.ControlURL == nil || *p.ControlURL == "" {', "if p.ControlURL == nil {\n\t\tp.ControlURL = new(protocol.TUNTailscale)\n\t}\n\tif *p.ControlURL == \"\" {")],
     ["TestTUNLoginServer"]),
    ("tun login: another server than the profile's", LAYER, "internal/server", "tunnode.go",
     [('if l.Prefs != nil && (l.Profile.ID != "" || l.Status.HaveNodeKey) && tunServer', "if false && tunServer")],
     ["TestTUNLoginServer"]),
    ("tun login: a key that is not saved goes to another server", LAYER, "internal/server", "tunnode.go",
     [('if l.Prefs != nil && (l.Profile.ID != "" || l.Status.HaveNodeKey) && tunServer', 'if l.Profile.ID != "" && tunServer')],
     ["TestTUNLoginServer"]),
    ("tun login: the key is in the error", LAYER, "internal/server", "tunnode.go",
     [("return withoutKey(err, p.AuthKey)", "return err")],
     ["TestTUNLoginKey"]),
    ("tun login: the key is in a warning", LAYER, "internal/server", "tunnode.go",
     [("health = append(health, redact.Keys(text))", "health = append(health, text)")],
     ["TestTUNLoginKey"]),
    ("tun connect: without a server", LAYER, "internal/server", "tunnode.go",
     [('if profile.ID == "" && prefs.ControlURL == "" {', 'if false && profile.ID == "" && prefs.ControlURL == "" {')],
     ["TestTUNConnect"]),
    ("tun exit node: before the login", LAYER, "internal/server", "tunnode.go",
     [('if profile.ID == "" {\n\t\t\t\treturn fmt.Errorf("%w: log in first, tailscaled',
       'if false && profile.ID == "" {\n\t\t\t\treturn fmt.Errorf("%w: log in first, tailscaled')],
     ["TestTUNExitNode"]),
    ("tun exit node: one that cannot be used", LAYER, "internal/server", "tunnode.go",
     [("err = supervisor.CheckExitNode(st, *p.ID)", "_ = supervisor.CheckExitNode")],
     ["TestTUNExitNode"]),
    ("tun exit node: a lost answer is certain", LAYER, "internal/server", "tunnode.go",
     [("case errors.As(err, &lost):", "case false && errors.As(err, &lost):")],
     ["TestTUNExitNode"]),
    ("tun node: an unknown exit node is none", LAYER, "internal/server", "tunnode.go",
     [("Exit: protocol.TUNExit{Status: protocol.TUNUnknown}}", "Exit: protocol.TUNExit{Status: protocol.TUNExitNone}}")],
     ["TestTUNNodeUnknown"]),
    ("tun node: unknown exit nodes are none", LAYER, "internal/server", "tunnode.go",
     [("\tif !running {\n\t\treturn\n\t}\n", "")],
     ["TestTUNNodeUnknown"]),
    ("tun logout: a profile without a key stays", LAYER, "internal/server", "tunnode.go",
     [('case profile.ID != "":\n\t\t\t// Without a key', 'case false:\n\t\t\t// Without a key')],
     ["TestTUNLogout"]),
    ("windows: anybody's pipe for tailscaled", LAYER, "internal/tunwin", "acl.go",
     [("if s.Owner != sidSystem && s.Owner != sidAdministrators {", "if false {")],
     ["TestCheckDaemonPipe"]),
    ("tun cli: logging out needs no yes", LAYER, "cmd/tailsocks", "tunnode.go",
     [("\tif !*yes {\n\t\treturn usageError(tunLogoutAsks)\n\t}\n", "\t_ = yes\n")],
     ["TestTUNNodeCommands"]),
]


def run(module, package, tests, overlay=None):
    """Returns (compiled, results by test, output)."""
    cmd = ["go", "test", "-count=1", "-v", "-run", "^(" + "|".join(tests) + ")$"]
    if module == CORE:
        cmd += ["-tags", TAGS]
    if overlay:
        cmd += ["-overlay", overlay]
    p = subprocess.run(cmd + ["./" + package], cwd=module, capture_output=True, text=True, errors="replace")
    out = p.stdout + p.stderr
    results = dict((m[1], m[0]) for m in re.findall(r"^--- (PASS|FAIL|SKIP): (\w+)", out, re.M))
    # A panic ends the program before the "--- FAIL" of the others.
    compiled = "[build failed]" not in out and "[setup failed]" not in out and re.search(r"^=== RUN", out, re.M) is not None
    return compiled, results, out


def check(module, package, file, changes, tests, tmp):
    path = os.path.normpath(os.path.join(module, package, file))  # the file may be in another package
    text = open(path).read()
    for old, new in changes:
        if text.count(old) != 1:
            return f"NOT CHECKED: the text is there {text.count(old)} times: {old.strip()[:70]!r}"
        text = text.replace(old, new)
    broken, overlay = os.path.join(tmp, os.path.basename(file)), os.path.join(tmp, "overlay.json")
    with open(broken, "w") as f:
        f.write(text)
    with open(overlay, "w") as f:
        json.dump({"Replace": {path: broken}}, f)

    _, before, out = run(module, package, tests)
    bad = [t for t in tests if before.get(t) != "PASS"]
    if bad:
        return f"NOT CHECKED: without the break {bad} did not pass\n{out[-1500:]}"
    compiled, after, out = run(module, package, tests, overlay)
    if not compiled:
        return "NOT CHECKED: the broken code did not compile\n" + out[-1500:]
    missed = [t for t in tests if after.get(t) != "FAIL"]
    if missed:
        return f"MISSED by {missed}: {after}"
    return "caught"


def main():
    wanted = sys.argv[1:]
    os.environ.setdefault("TS_LOGS_DIR", os.path.join(tempfile.mkdtemp(prefix="break-tests-logs-")))
    failed = 0
    for name, *rest in BREAKS:
        if wanted and not any(w in name for w in wanted):
            continue
        with tempfile.TemporaryDirectory(prefix="break-tests-") as tmp:
            result = check(*rest, tmp)
        failed += result != "caught"
        print(f"{name}: {result}", flush=True)
    print("every break was caught" if not failed else f"{failed} not caught or NOT CHECKED")
    sys.exit(1 if failed else 0)


main()
