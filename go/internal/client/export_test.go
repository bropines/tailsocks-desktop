package client

// ConnectVersion says hello with another version of the protocol.
var ConnectVersion = connect

func (o Options) Address() (string, error) { return o.address() }
