package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/tailscale/tailcat"
	"tailscale.com/feature"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

// drainLimit is how long the last bytes may take: the TCP stack is in this
// process, so without that they may never leave.
const drainLimit = 2 * time.Second

// pipe follows tailcatRelay.dial of Android's appctr/setup_relay.go
// (c2224f4b). But the relay is the one that the user has seen, so nobody is
// asked for a list. See cat.Pipe.
func pipe(in io.Reader, out io.Writer) error {
	input := bufio.NewReader(in)
	line, err := input.ReadBytes('\n')
	var r cat.PipeRequest
	if err != nil || json.Unmarshal(line, &r) != nil {
		return errors.New("the standard input ended, or it cannot be understood")
	}
	if err := r.Check(); err != nil {
		return err
	}
	// The layer says nothing before the answer. So whatever comes then is the
	// end of it, or somebody else.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	from, to := io.Pipe()
	defer from.Close()
	go func() {
		defer cancel()
		_, err := io.Copy(to, input)
		to.CloseWithError(err)
	}()

	cl, conn, why := dialPipe(ctx, r)
	if cl != nil {
		defer cl.Close()
	}
	if conn == nil {
		if ctx.Err() != nil {
			return nil // nobody waits
		}
		return json.NewEncoder(out).Encode(cat.PipeAnswer{Why: why})
	}
	if err := json.NewEncoder(out).Encode(cat.PipeAnswer{}); err != nil {
		conn.Close()
		return err
	}
	ended := make(chan struct{}, 2)
	for _, way := range []func(){
		func() { io.Copy(conn, from) },
		func() { io.Copy(out, conn) },
	} {
		go func() {
			way()
			ended <- struct{}{}
		}()
	}
	<-ended
	conn.Close()
	drain, done := context.WithTimeout(context.Background(), drainLimit)
	defer done()
	cl.DrainTCP(drain)
	return nil
}

// dialPipe returns a client also without a connection, if it has to be closed.
// The library is not ours to vouch for, but a panic only ends this process.
func dialPipe(ctx context.Context, r cat.PipeRequest) (*tailcat.Client, net.Conn, string) {
	var k key.NodePrivate
	var psk tailcat.PresharedKey
	if k.UnmarshalText([]byte(r.Server)) != nil || psk.UnmarshalText([]byte(r.PSK)) != nil {
		return nil, nil, cat.PipeUnknown // Check has seen both
	}
	ci := tailcat.ConnInfo{
		ServerPublic:      tailcat.NodePublic{NodePublic: k.Public()},
		ServerDiscoPublic: tailcat.DiscoPublicForNode(k),
		PresharedKey:      psk,
		Region:            []*tailcfg.DERPRegion{r.Relay},
	}
	cl := &tailcat.Client{Server: ci.Addr(), Logf: logger.Discard, DERPMapURL: noMap}
	ctx, cancel := context.WithTimeout(ctx, r.Limit)
	defer cancel()
	// This only uses the relay. The library gives each try ten seconds.
	var err error
	for {
		if _, err = cl.Ping(ctx); err == nil || ctx.Err() != nil || !errors.Is(err, context.DeadlineExceeded) {
			break
		}
	}
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return cl, nil, ""
	case err != nil && !errors.Is(err, context.DeadlineExceeded):
		return cl, nil, cat.PipeDown
	case err != nil:
		return cl, nil, reachable(r.Relay)
	}
	conn, err := cl.DialTCPPort(ctx, r.Port)
	if err != nil {
		return cl, nil, cat.PipeNobody
	}
	return cl, conn, ""
}

// reachable says why nobody has answered. With a proxy a direct connection says
// nothing, and the question has not said that there is one.
func reachable(relay *tailcfg.DERPRegion) string {
	ctx, cancel := context.WithTimeout(context.Background(), cat.PipeProbe)
	defer cancel()
	for _, n := range relay.Nodes {
		host := net.JoinHostPort(n.HostName, strconv.Itoa(cmp.Or(n.DERPPort, 443)))
		if usesProxy(host) {
			return cat.PipeUnknown
		}
		var d net.Dialer
		if conn, err := d.DialContext(ctx, "tcp", host); err == nil {
			conn.Close()
			return cat.PipeNobody
		}
	}
	return cat.PipeDown
}

// usesProxy asks the same as the library does for a relay.
func usesProxy(host string) bool {
	proxy, ok := feature.HookProxyFromEnvironment.GetOk()
	if !ok {
		return false
	}
	u, err := proxy(&http.Request{URL: &url.URL{Scheme: "https", Host: host}})
	return err != nil || u != nil
}
