package supervisor

// Tailnet Lock, as in core/TailnetLock.kt of the Android app (commit
// c2224f4be8167e51864d451da36895bbd815b58b). Unlike there, only a device
// without any signature can be signed: see lockWaits.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg/nodecap"
	"tailscale.com/tka"
	"tailscale.com/types/key"
)

// lockMost limits how many keys and how many devices of each kind are sent.
const lockMost = 200

// lockStatus needs an account that is connected. Before that, tailscaled has
// no network map, and would say that this device is not signed.
func (i *Instance) lockStatus(ctx context.Context) (*ipnstate.TailnetLockStatus, *ipnstate.PeerStatus, error) {
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err == nil {
		err = connected(st)
	}
	if err != nil {
		return nil, nil, err
	}
	ls, err := i.lc.TailnetLockStatus(ctx)
	if err == nil && (ls == nil || st.Self == nil) {
		err = errors.New("tailscaled said nothing about Tailnet Lock or this device")
	}
	return ls, st.Self, err
}

// Lock asks tailscaled about Tailnet Lock. It does not wait for other
// operations.
func (i *Instance) Lock(ctx context.Context) (l protocol.Lock, err error) {
	if err := i.needRunning(); err != nil {
		return l, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	ls, self, err := i.lockStatus(ctx)
	if err != nil {
		return l, err
	}
	return lockView(ls, lockOffered(self)), nil
}

// lockOffered says whether the control server offers the lock to this device.
// If it doesn't, tailscaled does not look for it, see its tkaSyncIfNeeded.
func lockOffered(self *ipnstate.PeerStatus) bool {
	return self.HasCap(nodecap.TailnetLock) || slices.Contains(self.Capabilities, nodecap.TailnetLock)
}

// lockOwn says whether a key is this device's own. A zero key is no key.
func lockOwn(ls *ipnstate.TailnetLockStatus, k key.NLPublic) bool {
	return !ls.PublicKey.IsZero() && k.Equal(ls.PublicKey)
}

// lockTrusted says whether this device can sign.
func lockTrusted(ls *ipnstate.TailnetLockStatus) bool {
	return ls.Enabled && slices.ContainsFunc(ls.TrustedKeys, func(k ipnstate.TKAKey) bool { return lockOwn(ls, k.Key) })
}

// lockWaits says whether a device that tailscaled has dropped has no signature
// yet. Others have one that is not accepted: the key that signed it is not
// trusted any more, or the device has a newer key, or somebody copied its
// keys. tailscaled does not say which of these it is.
func lockWaits(p *ipnstate.TKAPeer) bool {
	return p.NodeKeySignature.SigKind == tka.SigInvalid && !p.NodeKey.IsZero() && p.StableID != ""
}

func lockView(ls *ipnstate.TailnetLockStatus, offered bool) protocol.Lock {
	l := protocol.Lock{State: protocol.LockOff}
	if !ls.PublicKey.IsZero() {
		l.Key = ls.PublicKey.CLIString()
	}
	if ls.NodeKey != nil && !ls.NodeKey.IsZero() {
		l.NodeKey = ls.NodeKey.String()
	}
	if !ls.Enabled {
		if !offered {
			l.State = protocol.LockUnavailable
		}
		return l
	}
	l.State, l.Signed, l.Trusted = protocol.LockOn, ls.NodeKeySigned, lockTrusted(ls)
	for _, k := range ls.TrustedKeys {
		l.Keys = append(l.Keys, protocol.LockKey{
			Key: k.Key.CLIString(), Votes: k.Votes, Own: lockOwn(ls, k.Key),
			Auth: k.Metadata["purpose"] == "pre-auth key", // as in "tailscale lock status"
		})
	}
	l.Keys = l.Keys[:min(len(l.Keys), lockMost)] // tka itself allows 512
	for _, p := range ls.FilteredPeers {
		switch {
		case p == nil:
		case lockWaits(p):
			l.Waiting = append(l.Waiting, lockDevice(p))
		default:
			l.Refused = append(l.Refused, lockDevice(p))
		}
	}
	for _, list := range []*[]protocol.LockDevice{&l.Waiting, &l.Refused} {
		// tailscaled has them in a map.
		slices.SortFunc(*list, func(a, b protocol.LockDevice) int {
			return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Key, b.Key))
		})
		if more := len(*list) - lockMost; more > 0 {
			*list = (*list)[:lockMost]
			l.More += more
		}
	}
	return l
}

func lockDevice(p *ipnstate.TKAPeer) protocol.LockDevice {
	d := protocol.LockDevice{
		ID:   string(p.StableID),
		Name: webText(cmp.Or(strings.TrimSuffix(p.Name, "."), string(p.StableID))),
		Key:  p.NodeKey.String(),
	}
	for _, ip := range p.TailscaleIPs {
		d.IPs = append(d.IPs, ip.String())
	}
	d.IPs = d.IPs[:min(len(d.IPs), listMost)]
	return d
}

// LockSign signs the key of one device. It asks tailscaled again first, and
// signs nothing if the device or its key is not exactly what the user saw.
func (i *Instance) LockSign(ctx context.Context, id string, k key.NodePublic) error {
	i.op.Lock()
	defer i.op.Unlock()
	if err := i.needRunning(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	ls, _, err := i.lockStatus(ctx)
	if err != nil {
		return err
	}
	if !ls.Enabled {
		return fmt.Errorf("%w: tailscaled does not use Tailnet Lock", ErrState)
	}
	if !lockTrusted(ls) {
		return fmt.Errorf("%w: the key of this device is not trusted, so it cannot sign", ErrState)
	}
	waits := func(p *ipnstate.TKAPeer) bool {
		return p != nil && lockWaits(p) && string(p.StableID) == id && p.NodeKey == k
	}
	if !slices.ContainsFunc(ls.FilteredPeers, waits) {
		return fmt.Errorf("%w: no device with this key waits for a signature any more", ErrState)
	}
	// Without a key for rotation, "tailscale lock sign" sends a zero one too.
	err = i.lc.TailnetLockSign(ctx, k, key.NLPublic{}.Verifier())
	if err != nil && ctx.Err() != nil {
		return fmt.Errorf("there was no answer in time, so it is not known whether the device was signed; look at the list again: %w", err)
	}
	return err
}
