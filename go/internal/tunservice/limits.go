package tunservice

// Codes for Status.Limits, of all systems. Their meaning never changes; a new
// limit gets a new code. docs/TUN.md has the list for people.
const (
	// At the start of the computer traffic goes out directly until the
	// service has loaded the block.
	LimitNotAtBoot = "not_at_boot"
	// At the start of the computer the block depends on a unit of its own. If
	// that is not enabled or fails, traffic goes out directly until the
	// service has loaded the block.
	LimitBootNeedsUnit = "boot_needs_unit"
	// It is not known whether the block holds in the first moments of the
	// start of the computer.
	LimitBootNotKnown = "boot_not_known"

	// Another program with an administrator's rights can end the block, and
	// ours is not asked.
	LimitOtherProgramsCanEndIt = "other_programs_can_end_it"
	// A block that was ended or changed is noticed only at a regular look,
	// some seconds later, and traffic goes out meanwhile.
	LimitNoticedLate = "noticed_late"
	// A block that was ended or changed is usually noticed at once, but
	// traffic goes out until it is back. Nobody puts it back while the
	// service is stopped.
	LimitGapAfterRemoval = "gap_after_removal"

	// The tailscaled that is let out is known by its user and group, not as
	// a program: any program that root starts with our group gets out.
	LimitRootWithOurGroup = "root_with_our_group"
	// The same with the mark that tailscaled gives its own sockets.
	LimitRootWithOurMark = "root_with_our_mark"
	// All connections of tailscaled get out, also one that is meant for the
	// tunnel while the system has no route into it.
	LimitTailscaledWithoutRoute = "tailscaled_without_route"

	// IPv6 neighbour discovery packets may be sent to any address.
	LimitNeighbourDiscoveryAnywhere = "neighbour_discovery_anywhere"
	// What an administrator's program writes straight to a network card is
	// not seen.
	LimitRawFrames = "raw_frames"
	// Frames that a bridge passes on without routing are not seen, such as
	// those of a virtual machine that is bridged to a network card.
	LimitBridgedFrames = "bridged_frames"
	// It is not known what the block does with the traffic of virtual
	// machines and containers.
	LimitVirtualMachinesNotKnown = "virtual_machines_not_known"
	// Connections that another program's pf rules allowed before the block
	// go on.
	LimitEarlierConnections = "earlier_connections"

	// The local network is closed with the block, also if "allow LAN access"
	// is on.
	LimitLANClosed = "lan_closed"
	// Outside the tunnel the ports 53 and 853 are closed for tailscaled too.
	// A control server, relay or device that uses them is not reached there.
	LimitDNSPortsClosed = "dns_ports_closed"
	// While the tunnel does not work, tailscaled may not find a control
	// server that is given by its name, so TUN may not come back by itself.
	LimitControlByName = "control_by_name"
	// If the owner turned the lookup in the current network's DNS on (see
	// Looker), port 53 of its servers is open while one runs, for what the
	// system cannot tell from our small program: on Linux a program of root
	// with its mark, on Windows one of LocalService that controls it.
	LimitLookupException = "lookup_exception"
)

// EveryBlockLimits are those of every system.
func EveryBlockLimits() []string {
	return []string{LimitOtherProgramsCanEndIt, LimitRawFrames, LimitDNSPortsClosed, LimitControlByName}
}
