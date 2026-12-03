// Package tunmac is the macOS side of the TUN service: who may call it, how
// tailscaled is started and stopped, what it may leave behind, and the block
// of the kill switch. docs/TUN.md has the design, tunservice the part that
// all systems share.
//
// The decisions are in files that are built and tested on every system but
// Windows. Only the files named *_darwin.go talk to macOS, and nothing of
// them has run: docs/TUN-TESTS.md has the steps for a disposable VM. No test
// here calls pfctl, route, scutil, networksetup or launchctl, except those in
// real_darwin_test.go, which run only with their flag in a VM that has the
// marker file (vmonly.MacRefusal).
//
// # Who may do what
//
//   - Every user may connect to the service's socket and ask for the status.
//   - The owner, one user's UID in state.json, may turn TUN on and off and
//     change its settings, and may change the node through tailscaled's
//     LocalAPI like upstream's "operator" (patch 82).
//   - Root may only choose the owner, which turns TUN off, and allow
//     Tailscale SSH. A member of the group "admin" becomes root with sudo;
//     without it they are a user like any other, for the service and for
//     LocalAPI, because nothing has asked for their password.
//   - Who a caller is comes from the socket (LOCAL_PEERCRED), never from the
//     caller. The process number (LOCAL_PEERPID) is only compared with the
//     tailscaled that the service started itself, and only for a caller
//     that is root.
//
// # The block
//
// Rules of the packet filter pf in an anchor of our own, see pf.go. What they
// promise: while they are in place and pf uses them, a packet leaves the
// computer only on loopback, on our tunnel, from a TCP or UDP socket of root
// with our group, or as DHCP or IPv6 neighbour discovery, and with "allow LAN
// access" to the local network. Off loopback and the tunnel the ports 53 and
// 853 are closed to all of these, also to tailscaled.
//
// What pf cannot do, so that the block does not promise it:
//
//   - It cannot tell programs apart. "Our tailscaled" is "a socket of root
//     with the group 842842". Root can start any program that way. An
//     ordinary user cannot: only root sets a group that it is not in.
//   - So it lets out every connection of tailscaled, also one that is meant
//     for the tunnel while the system has no route into it.
//   - It knows the socket only for TCP and UDP. Other packets of tailscaled
//     are blocked.
//   - It cannot match the hop limit, so the IPv6 neighbour discovery types
//     may be sent anywhere, by anyone.
//   - It does not see what root writes straight to a network card (BPF).
//   - Our rules count only while the main ruleset looks into "com.apple/*",
//     as Apple's /etc/pf.conf does, and while pf is enabled. Another
//     program that loads its own main ruleset, or disables pf, ends the
//     block. The service sees that at its look every five seconds, says so,
//     and puts back what is ours to put back: our rules and our reference
//     to pf. It never loads a main ruleset. Until then traffic gets out.
//   - A rule of another program that pf evaluates before ours, or an
//     interface that another program told pf to skip, lets traffic out.
//   - States that another program's rules made before the block go on.
//   - pf forgets everything when the computer starts. The service loads the
//     block again when launchd starts it, which is not before the network.
//
// A block that none of this can open needs a Network Extension (a packet
// tunnel with includeAllNetworks, or a content filter), which needs Apple's
// paid developer programme. That is only described in docs/TUN.md.
//
// # The order of steps
//
// Start: the owner's UID is checked, then that only root can replace
// tailscaled, then the folders are made and the log is trimmed, then the
// process is started with its own session, as root with the block's group,
// on the tunnel utun842. tunservice has set up the block before, if it must.
//
// Stop: TERM, then after ten seconds KILL, both only for the process with
// the recorded number and start time.
//
// # What can fail, and what then
//
//   - tailscaled or a folder above it can be changed by others than root:
//     nothing is started and no process counts as certainly ours. Unblock and
//     Reset do not need the program.
//   - pfctl fails or prints what is not understood: Block fails, tunservice
//     starts no tailscaled and shows "unknown".
//   - utun842 is taken: tailscaled ends, tunservice tries again and gives up
//     with the reason.
//   - The service ends, however: tailscaled runs on, launchd starts the
//     service again, and the new one finds it. Without the service it cannot
//     select an exit node and ends (patch 84). The block stays.
//   - Our reference to pf cannot be written down: it is given back at once
//     and Block fails, so that none is ever held that nobody can release.
package tunmac
