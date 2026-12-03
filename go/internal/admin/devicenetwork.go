package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"net/netip"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// maxEndpoints are shown of one device.
const maxEndpoints = 20

// tsNetworkAnswer is what Android's AdminModels.kt (a9dae8cc) knows about the
// network of a device. Each part is read by itself, so that one with another
// shape does not hide the others.
type tsNetworkAnswer struct {
	ID      string          `json:"id"`
	NodeID  string          `json:"nodeId"`
	Network json.RawMessage `json:"clientConnectivity"`
	Blocks  json.RawMessage `json:"blocksIncomingConnections"`
}

type tsNetwork struct {
	Endpoints json.RawMessage `json:"endpoints"`
	Varies    json.RawMessage `json:"mappingVariesByDestIP"`
	Latency   json.RawMessage `json:"latency"`
	Supports  json.RawMessage `json:"clientSupports"`
}

type tsSupports struct {
	IPv6 json.RawMessage `json:"ipv6"`
	PCP  json.RawMessage `json:"pcp"`
	PMP  json.RawMessage `json:"pmp"`
	UDP  json.RawMessage `json:"udp"`
	UPnP json.RawMessage `json:"upnp"`
}

type tsLatency struct {
	Preferred bool     `json:"preferred"`
	Ms        *float64 `json:"latencyMs"`
}

// part reads one part. Missing and null were not reported.
func part[T any](raw json.RawMessage, unread *bool) *T {
	if raw = bytes.TrimSpace(raw); len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil
	}
	out := new(T)
	if json.Unmarshal(raw, out) != nil {
		*unread = true
		return nil
	}
	return out
}

func (a tsNetworkAnswer) view() (out protocol.AdminDeviceNetwork) {
	unread := &out.Unread
	out.Blocks = part[bool](a.Blocks, unread)
	network := part[tsNetwork](a.Network, unread)
	if network == nil {
		return out
	}
	out.Reported = true
	out.Varies = part[bool](network.Varies, unread)
	if s := part[tsSupports](network.Supports, unread); s != nil {
		out.UDP, out.IPv6 = part[bool](s.UDP, unread), part[bool](s.IPv6, unread)
		out.UPnP, out.PMP, out.PCP = part[bool](s.UPnP, unread), part[bool](s.PMP, unread), part[bool](s.PCP, unread)
	}
	if all := part[map[string]json.RawMessage](network.Latency, unread); all != nil {
		relay(&out, *all)
	}
	if all := part[[]string](network.Endpoints, unread); all != nil {
		for _, text := range *all {
			if _, err := netip.ParseAddrPort(text); err != nil {
				out.Unread = true
			} else if len(out.Endpoints) < maxEndpoints {
				out.Endpoints = append(out.Endpoints, clean(text))
			} else {
				out.EndpointsMore++
			}
		}
	}
	return out
}

// relay is the home region, or otherwise the fastest one, as on Android. But
// here it says which of them it is.
func relay(out *protocol.AdminDeviceNetwork, all map[string]json.RawMessage) {
	best := math.Inf(1)
	for _, region := range slices.Sorted(maps.Keys(all)) {
		l := part[tsLatency](all[region], &out.Unread)
		if l == nil || region == "" {
			continue
		}
		// More than a minute, or less than nothing, is no latency.
		if l.Ms != nil && (*l.Ms < 0 || *l.Ms > 60_000) {
			out.Unread, l.Ms = true, nil
		}
		ms := math.Inf(1)
		if l.Ms != nil {
			ms = *l.Ms
		}
		if !l.Preferred && ms >= best {
			continue
		}
		best, out.Relay, out.Milliseconds, out.Fastest = ms, clean(region), nil, !l.Preferred
		if l.Ms != nil {
			rounded := int(math.Round(ms))
			out.Milliseconds = &rounded
		}
		if l.Preferred {
			return
		}
	}
}

// DeviceNetwork reads one device. The answer does not stay in memory.
func (c *Console) DeviceNetwork(ctx context.Context, p protocol.AdminOneParams) (out protocol.AdminDeviceNetwork, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if !validID(p.ID) {
		return out, bad(errors.New("the device is no ID"))
	}
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	b, err := s.backend(ctx)
	if err != nil {
		return out, err
	}
	t, ok := b.(tailscale)
	if !ok {
		return out, unsupported("Headscale does not say what a device has reported about its network")
	}
	at := c.now().Unix() // from before the request, so it is never newer than it says
	res, err := t.readDevice(ctx, p.ID)
	if err != nil {
		return out, err
	}
	answer, err := decode[tsNetworkAnswer](res, "the device")
	if err != nil {
		return out, err
	}
	if answer.ID != p.ID && answer.NodeID != p.ID {
		return out, unclear("the device")
	}
	out = answer.view()
	out.At = at
	return out, nil
}
