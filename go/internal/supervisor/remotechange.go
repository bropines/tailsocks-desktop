package supervisor

import (
	"context"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
)

func (i *Instance) RemoteChoices(ctx context.Context, node string) (p protocol.RemoteChoices) {
	refused := i.remoteAsk(ctx, node, func(c *remote.Client, token string) (err error) {
		p, err = c.Choices(ctx, node, token)
		return err
	})
	if refused != nil {
		return protocol.RemoteChoices{Refused: refused} // and not a part of it
	}
	return p
}

// RemoteChange never repeats anything, whatever the answer is. The log says
// what was asked for and how it ended, without names and values.
func (i *Instance) RemoteChange(ctx context.Context, p protocol.RemoteChangeParams) (out protocol.RemoteChanged) {
	out.Refused = i.remoteAsk(ctx, p.Node, func(c *remote.Client, token string) (err error) {
		out, err = c.Change(ctx, token, p)
		return err
	})
	i.logRemote("change", out.Refused)
	return out
}

func (i *Instance) RemoteConfirm(ctx context.Context, p protocol.RemoteConfirmParams) (out protocol.RemoteConfirmed) {
	out.Refused = i.remoteAsk(ctx, p.Node, func(c *remote.Client, token string) error {
		return c.Confirm(ctx, p.Node, token, p.Guard)
	})
	i.logRemote("confirmation", out.Refused)
	return out
}

func (i *Instance) logRemote(what string, refused *protocol.RemoteRefusal) {
	switch {
	case refused == nil:
		i.logf("managed device: the %s was accepted", what)
	case refused.Unknown:
		i.logf("managed device: the result of the %s is not known (%s)", what, refused.Code)
	default:
		i.logf("managed device: the %s was refused (%s)", what, refused.Code)
	}
}
