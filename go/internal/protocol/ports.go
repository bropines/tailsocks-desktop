package protocol

// MethodAccountPorts changes the ports of the proxies. An account that runs is
// restarted once, and connections through its proxies break. If it cannot
// start with the new ports, the answer is an error that says so, the account
// is ProcessFailed, and the new ports stay. With any other error nothing has
// changed. Account.SocksAddr and HTTPAddr always show which is true.
//
// Programs that use an old port, also the system's proxy, are not changed.
const MethodAccountPorts = "account.ports" // PortsParams -> Account

// PortsParams changes only the fields that are present. A port is from 1024
// to 65535, or 0: then TailSocks chooses a free one now, and it stays.
type PortsParams struct {
	ID    string `json:"id"`
	Socks *int   `json:"socks,omitempty"`
	HTTP  *int   `json:"http,omitempty"`
}
