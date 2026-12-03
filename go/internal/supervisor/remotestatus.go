package supervisor

import (
	"context"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
)

// remoteAsk gives ask the token of a pairing. If the device does not accept it
// any more, the token is deleted: it would only be sent again.
func (i *Instance) remoteAsk(ctx context.Context, node string, ask func(c *remote.Client, token string) error) *protocol.RemoteRefusal {
	tailnet, err := i.remoteTailnet(ctx)
	if err != nil {
		return remote.AsRefusal(err)
	}
	r, err := i.pairings.Get(node, tailnet.id)
	if err == nil {
		err = ask(i.remoteClient(tailnet), r.Token)
	}
	if err == nil {
		return nil
	}
	refused := remote.AsRefusal(err)
	if refused.Code != protocol.RemoteUnauthorized {
		return refused
	}
	if r.Until > 0 && r.Until <= time.Now().Unix() {
		refused.Code = protocol.RemoteExpired
	}
	if err := i.pairings.Remove(node, r.Token); err != nil {
		refused.Message = "deleting the token here failed: " + remote.Clean(err.Error(), 200)
		i.logf("pairings with managed devices: %v", err)
	}
	i.cfg.OnChange()
	return refused
}

func (i *Instance) RemoteStatus(ctx context.Context, node string) (s protocol.RemoteState) {
	s.Refused = i.remoteAsk(ctx, node, func(c *remote.Client, token string) (err error) {
		s.Status, err = c.Status(ctx, node, token)
		return err
	})
	return s
}

// RemoteText asks twice: first for what we may do, and then for the text.
func (i *Instance) RemoteText(ctx context.Context, p protocol.RemoteTextParams) (t protocol.RemoteText) {
	t.Refused = i.remoteAsk(ctx, p.Node, func(c *remote.Client, token string) (err error) {
		t, err = c.Text(ctx, p.Node, token, p.Log)
		return err
	})
	return t
}

func (i *Instance) RemoteFiles(ctx context.Context, node string) (f protocol.RemoteFiles) {
	f.Refused = i.remoteAsk(ctx, node, func(c *remote.Client, token string) (err error) {
		f.Files, err = c.Files(ctx, node, token)
		return err
	})
	return f
}

func (i *Instance) RemoteStorage(ctx context.Context, p protocol.RemoteStorageParams) (s protocol.RemoteStorage) {
	s.Refused = i.remoteAsk(ctx, p.Node, func(c *remote.Client, token string) (err error) {
		s, err = c.Storage(ctx, token, p)
		return err
	})
	return s
}
