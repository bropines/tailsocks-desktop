package supervisor

import (
	"context"
	"fmt"

	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
)

// DERP returns the relays that the account uses now, and the devices that it
// sees, with their home relays. It only asks its tailscaled for what that
// already has. Nothing is sent or measured. It does not hold the lock for
// operations.
func (i *Instance) DERP(ctx context.Context) (*tailcfg.DERPMap, *ipnstate.Status, error) {
	v, err := i.connectedView()
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	relays, err := i.lc.CurrentDERPMap(ctx)
	if err != nil {
		return nil, nil, err
	}
	st, err := i.lc.Status(ctx)
	if err == nil {
		err = connected(st)
	}
	if err == nil && (st.Self == nil || v.Self == nil || string(st.Self.ID) != v.Self.ID) {
		err = fmt.Errorf("%w: the account is another device now", ErrState)
	}
	if err != nil {
		return nil, nil, err
	}
	return relays, st, nil
}
