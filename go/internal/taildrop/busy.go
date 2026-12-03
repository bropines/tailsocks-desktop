package taildrop

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	why "github.com/bropines/tailsocks-desktop/go/internal/reason"
	"tailscale.com/ipn"
)

// A device takes one transfer of a name from a device at a time, and refuses
// another one with "409 Conflict: file already exists". It may still wait for
// one whose sender has ended without closing the connection. So the send is
// tried again, see the VM test kit (not published)
//
// A refused attempt gave the device nothing, but that alone does not make
// another one safe:
//   - The earlier transfer may have all of its bytes, and only its answer is
//     missing. Then the device keeps that file, and would get it twice. So it
//     is recorded before the last bytes are given away (send.Whole), and then
//     only the user can try again.
//   - The earlier transfer may still run, for example one of the CLI. Devices
//     without our patch 03 cut its partial file before they refuse. All
//     transfers of this node go through its tailscaled, so its list must say
//     that ours is over and that no other one runs. If that is not known,
//     nothing is sent. One that begins right after this look is not seen.
var (
	busyFirst = time.Second
	busyMost  = 15 * time.Second
	// A device with keepalive lets go after 15 seconds if the sender answers
	// again, and by its settings after 15+9*15 seconds if it does not. One
	// with netstack's defaults had not after 8 minutes, and may need more
	// than two hours. Waiting a bit longer would not help there.
	busyLimit = 3 * time.Minute
)

// closing is how long a transfer that was broken off gets to close its
// connection before its tailscaled ends. Nothing tells whether the device
// has noticed: the list of transfers only says that the request is over, but
// netstack may still have to send the end. 2 seconds were enough in 20 of 20
// runs, and without them 28 of 41 left the device busy.
var closing = 2 * time.Second

var (
	errBusy = errors.New("the device still keeps an earlier transfer of a file with this name open, and refused " +
		"this one. It may do so for hours. Send the file under another name, or restart Tailscale or TailSocks " +
		"on that device and try again")
	errMaybeThere = errors.New("the device still keeps an earlier transfer of a file with this name open, and may " +
		"already have that whole file. So this one is not tried again by itself. Look on the device first")
)

// isBusy needs the whole text: the device chooses what its answers say.
func isBusy(err error) bool {
	return err != nil && strings.TrimSpace(err.Error()) == "409 Conflict: file already exists"
}

// reason is what the app needs to say it in the user's language.
func reason(err error) string {
	switch {
	case errors.Is(err, errBusy):
		return protocol.SendReasonBusy
	case errors.Is(err, errMaybeThere):
		return protocol.SendReasonMaybeThere
	case errors.Is(err, Stopped):
		return protocol.ReasonStopped
	case errors.Is(err, Disconnected):
		return protocol.ReasonDisconnected
	case errors.Is(err, LoggedOut):
		return protocol.ReasonLoggedOut
	}
	return why.Of(err)
}

// outgoing sums up tailscaled's transfers of one name to one device.
type outgoing struct {
	latest  time.Time // when the last one began
	running int
}

type target struct{ node, name string }

// Outgoing takes tailscaled's list of all transfers since it started.
func (b *Box) Outgoing(files []*ipn.OutgoingFile) {
	list := map[target]outgoing{}
	for _, f := range files {
		name := f.Name // with one file in a request it is escaped
		names := []string{name}
		if plain, err := url.PathUnescape(name); err == nil && plain != name {
			names = append(names, plain)
		}
		for _, name := range names {
			t := target{string(f.PeerID), name}
			o := list[t]
			if f.Started.After(o.latest) {
				o.latest = f.Started
			}
			if !f.Finished {
				o.running++
			}
			list[t] = o
		}
	}
	b.mu.Lock()
	b.outgoing = list
	b.mu.Unlock()
}

// pushPatiently sends one file, and waits while the device is busy with an
// earlier transfer. Nothing else is tried again.
func (b *Box) pushPatiently(ctx context.Context, s send) error {
	t := target{s.Node, s.Name}
	began := time.Now()
	err := b.push(ctx, s)
	end := time.Now().Add(busyLimit)
	for pause := busyFirst; isBusy(err); pause = min(2*pause, busyMost) {
		if b.mayBeThere(t) {
			return errMaybeThere
		}
		left := time.Until(end)
		if left <= 0 {
			return errBusy
		}
		b.setBusy(true)
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-time.After(min(pause, left)):
		}
		// The list must be from after our attempt began, so it must have one
		// that began then. tailscaled starts a new list when it starts, so
		// the number of entries would say nothing.
		if o := b.transfers(t); !o.latest.Before(began) && o.running == 0 {
			began = time.Now()
			err = b.push(ctx, s)
		}
	}
	return err
}

func (b *Box) transfers(t target) outgoing {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.outgoing[t]
}

// mayBeThere reports whether the device may have all of a file with this name
// from a send that never got its answer.
func (b *Box) mayBeThere(t target) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, s := range b.st.Sends {
		if s.Whole && s.Node == t.node && s.Name == t.name {
			return true
		}
	}
	return false
}

func (b *Box) setBusy(busy bool) {
	b.mu.Lock()
	changed := b.current != nil && b.current.busy != busy
	if changed {
		b.current.busy = busy
	}
	b.mu.Unlock()
	if changed {
		b.cfg.Changed()
	}
}

// setWhole records whether the device may have the whole file. The bytes that
// make it so are only given away once it is on the disk.
func (b *Box) setWhole(id string, whole bool) error {
	return b.change(func(st *state) {
		for n := range st.Sends {
			if st.Sends[n].ID == id {
				st.Sends[n].Whole = whole
			}
		}
	})
}

// Settle gives a transfer that has just been broken off the time to close its
// connection. Without one it does not wait, and it never waits for an answer.
func (b *Box) Settle() {
	b.mu.Lock()
	left := time.Until(b.broke.Add(closing))
	b.mu.Unlock()
	if left > 0 {
		time.Sleep(min(left, closing))
	}
}
