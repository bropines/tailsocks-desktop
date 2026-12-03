// Package tunwin is the Windows side of the TUN service: who may call it,
// how tailscaled.exe is started and stopped, what it may leave behind, and
// the block of the kill switch. docs/TUN.md has the design, tunservice the
// part that all systems share.
//
// The decisions are in files that are built and tested on every system.
// Only the files named *_windows.go talk to Windows, and nothing of them has
// run there: the VM test kit (not published) has the steps that try them in the test VM.
//
// # Who may do what
//
//   - Every local user may connect to the service's pipe and ask for the
//     status. Callers from other computers are refused by the pipe itself.
//   - The owner, one user's SID in state.json, may turn TUN on and off and
//     change its settings, and is the only user whose programs may use
//     tailscaled's LocalAPI (patch 82).
//   - An administrator whose token has the rights turned on may only choose
//     the owner. That turns TUN off. The system is treated the same way.
//   - Who a caller is comes from the token of its connection, read anew for
//     every connection, never from a process number and never from what the
//     caller says. A caller that hides its identity is refused.
//   - Only administrators can make the pipe's name, serve an instance of it,
//     or change the service's folder, tailscaled.exe and the folders above
//     it. The service checks the folders before it uses them and the client
//     checks the pipe before it talks.
//
// # States of the block, as this package sees them
//
//	off       nothing of ours is in the Windows Filtering Platform
//	on        all persistent and boot-time filters are there; the tunnel's
//	          filters are there only while our tailscaled runs
//	damaged   some are missing: an Install failed half way, or another
//	          program deleted them
//
// Block moves to "on" or returns an error and leaves "damaged", which is
// never more open than before: the filters that block are added last.
// Unblock moves to "off" and goes on after an error, the blocking filters
// first, so a failure leaves as much open as possible; after it nothing
// brings the block back. Blocking tells tunservice the real state; tunservice
// moves "damaged" back to "on" with Block while it wants the block, and says
// in the status that it was gone. Watch only follows the tunnel.
//
// The block is wanted only while TUN is on with the kill switch and an exit
// node is selected or not known: tailscaled tells the service before it uses
// one, over the service's pipe, and waits (patch 84, tunservice's ExitNode).
// The local network is always closed by the block on Windows.
//
// # The order of steps
//
// Start: the owner's SID is checked, then tailscaled.exe and its folders,
// then the log is rotated, then the process is started with a pipe as its
// standard input. tunservice has set up the block before, if it must.
//
// Stop: the standard input is closed, which is the request to end; then up
// to stopGrace is waited; only then the process is ended by force, on a
// handle whose start time was compared; then the tunnel's filters go.
//
// The tunnel: tailscaled makes the adapter some seconds after it starts.
// Until then the block lets nothing but tailscaled itself out. When the
// adapter is there, its number is read and the filters are replaced. When
// tailscaled has ended, they are removed, since Windows may give the number
// to another program's adapter.
//
// # What can fail, and what then
//
//   - The folder or the program can be changed by a user: nothing is
//     started, the block is not set up, and the reason is shown. Unblock
//     and Reset do not need the program.
//   - The filtering platform refuses: Block fails, tunservice starts no
//     tailscaled and shows "unknown".
//   - The tunnel's number cannot be read or set: the filters stay as they
//     are, it is logged once and tried again every second. Traffic through
//     the tunnel is blocked meanwhile, never opened.
//   - It is not known whether tailscaled runs: nothing is stopped and the
//     tunnel's filters are not touched.
//   - tailscaled does not end when asked: it is ended by force and leaves
//     its DNS rules. tunservice's cleanup removes them, if its rules allow.
//   - The service itself ends, however: tailscaled's input closes and it
//     ends cleanly by itself. The block stays. The tunnel's filters go with
//     the service's process: they are in a dynamic session of the filtering
//     platform (wfpblock), so no other adapter can get through on the old
//     number. NOT CHECKED on Windows.
//   - The thread that read a caller's token cannot stop acting as the
//     caller: the service ends at once rather than run as someone else.
//
// # Races
//
//   - All of the block's state is under one lock, so Watch cannot set up
//     what an Unblock has just removed.
//   - A process number is never used without its start time.
//   - Between the check for another client and the start, such a client
//     can appear. tunservice's later warning is all there is against that.
//   - An exit node is not used before the block is there: tailscaled waits
//     for the service's answer, and ends if there is none.
//   - A tailscaled.exe of ours that still ends after a crash is not taken
//     for another client: tunservice waits for it (ErrLeftover).
//   - The filters are added one by one, not in one transaction. The order
//     makes every step in between safe, not atomic.
package tunwin
