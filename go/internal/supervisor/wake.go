package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	wakeTimeout = 20 * time.Second
	wakeAnswer  = 16 << 10
)

// ParseMAC makes the one form of a MAC address (six bytes, lower case, with
// colons), or says that it is none.
func ParseMAC(s string) (string, error) {
	mac, err := net.ParseMAC(strings.TrimSpace(s))
	if err != nil || len(mac) != 6 {
		return "", errors.New("this is no MAC address: it has six bytes, like 00:11:22:33:44:55")
	}
	return mac.String(), nil
}

// Wake asks the node to send a Wake-on-LAN packet for mac, through its peerAPI.
// The server has checked the MAC address. It connects through tailscaled, to
// the node's own tailnet address, and nowhere else.
func (i *Instance) Wake(ctx context.Context, node, mac string) (res protocol.WakeResult, err error) {
	if err := i.needRunning(); err != nil {
		return res, err
	}
	ctx, cancel := context.WithTimeout(ctx, wakeTimeout)
	defer cancel()
	st, err := i.lc.Status(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return res, err
	}
	if st.Self != nil && string(st.Self.ID) == node {
		return res, fmt.Errorf("%w: choose another device: this computer cannot wake through itself", ErrState)
	}
	for _, p := range st.Peer {
		if node == "" || string(p.ID) != node {
			continue
		}
		if !p.Online {
			return res, fmt.Errorf("%w: this device is offline, so it cannot send the packet", ErrState)
		}
		host, port, ok := peerAPIAddr(p.PeerAPIURL, p.TailscaleIPs)
		if !ok {
			return protocol.WakeResult{State: protocol.WakeUnsupported, Detail: "the device does not offer a peerAPI"}, nil
		}
		return i.wakeVia(ctx, host, port, mac), nil
	}
	return res, fmt.Errorf("%w: this device is not there", ErrState)
}

// peerAPIAddr is the node's peerAPI, but only at one of its own addresses.
func peerAPIAddr(urls []string, own []netip.Addr) (host, port string, ok bool) {
	for _, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "http" || u.Port() == "" {
			continue
		}
		if ip, err := netip.ParseAddr(u.Hostname()); err == nil && slices.Contains(own, ip) {
			return u.Hostname(), u.Port(), true
		}
	}
	return "", "", false
}

func (i *Instance) wakeVia(ctx context.Context, host, port, mac string) protocol.WakeResult {
	unknown := func(format string, args ...any) protocol.WakeResult {
		return protocol.WakeResult{State: protocol.WakeUnknown, Detail: webText(fmt.Sprintf(format, args...))}
	}
	tr := &http.Transport{
		DialContext:       func(ctx context.Context, _, _ string) (net.Conn, error) { return dialTailnet(ctx, i.lc, host, port) },
		DisableKeepAlives: true,
	}
	defer tr.CloseIdleConnections()
	body := url.Values{"mac": {mac}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+net.JoinHostPort(host, port)+"/v0/wol", strings.NewReader(body))
	if err != nil {
		return unknown("%v", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := tr.RoundTrip(req) // follows nothing
	if err != nil {
		return unknown("the device did not answer: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, wakeAnswer))
	switch resp.StatusCode {
	case http.StatusOK:
		var got struct {
			SentTo []string
			Errors []string
		}
		if json.Unmarshal(raw, &got) != nil {
			return unknown("the answer of the device is not understood")
		}
		out := protocol.WakeResult{State: protocol.WakeSent, SentTo: listTexts(got.SentTo), Errors: listTexts(got.Errors)}
		if len(got.SentTo) == 0 {
			out.State = protocol.WakeNotSent
		}
		return out
	case http.StatusForbidden:
		return protocol.WakeResult{State: protocol.WakeRefused, Detail: webText(strings.TrimSpace(string(raw)))}
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return protocol.WakeResult{State: protocol.WakeUnsupported, Detail: webText(strings.TrimSpace(string(raw)))}
	}
	return unknown("the device answered %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
}
