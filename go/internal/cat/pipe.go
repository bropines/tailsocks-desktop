package cat

import (
	"errors"
	"strings"
	"time"

	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
)

// Pipe is one more command of tailsocks-cat. It is one connection to a port of
// a server, without any port here. It reads one line with a PipeRequest and
// writes one with a PipeAnswer. After a good answer, its standard input goes to
// the server, and what the server says comes to its standard output. It ends
// when one of the two does, so also when the layer does. The client has a new
// key each time, and nothing is kept.
const Pipe = "pipe"

// MaxPipeLimit is for the way to the server, not for the connection.
const MaxPipeLimit = time.Minute

// PipeProbe is how much longer it takes to find out why nobody answers.
const PipeProbe = 3 * time.Second

// PipeRequest holds secrets. It is only ever written to the standard input.
type PipeRequest struct {
	// Server is the private key of the server, "privkey:…". Whoever knows the
	// code that it is made from is allowed to connect, see package tvsend.
	Server string              `json:"server"`
	PSK    string              `json:"psk"` // "psk:…"
	Relay  *tailcfg.DERPRegion `json:"relay"`
	Port   uint16              `json:"port"`
	Limit  time.Duration       `json:"limit"`
}

// Check has no secrets in its error.
func (r PipeRequest) Check() error {
	var k key.NodePrivate
	if k.UnmarshalText([]byte(r.Server)) != nil || k.IsZero() {
		return errors.New("the server's key is missing or damaged")
	}
	if psk, ok := strings.CutPrefix(r.PSK, "psk:"); !ok || strings.Trim(psk, "0") == "" {
		return errors.New("the pre-shared key is missing")
	}
	if r.Port == 0 || r.Limit <= 0 || r.Limit > MaxPipeLimit {
		return errors.New("the port or the time limit is wrong")
	}
	return CheckRelay(r.Relay)
}

// What PipeAnswer.Why can be.
const (
	PipeDown   = "down"   // this computer does not get to the relay
	PipeNobody = "nobody" // it does, but the server does not answer
	// PipeUnknown is one of the two. It is not known which.
	PipeUnknown = "unknown"
)

// PipeAnswer has no secrets. Why is empty if there is a connection.
type PipeAnswer struct {
	Why string `json:"why,omitempty"`
}
