package taildrop

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// What another device answers is only its words, which stay.
func TestReasons(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{nil, ""},
		{errByUser, ""},
		{explain(errors.New("400 Bad Request: invalid filename")), protocol.ReasonFileName},
		{explain(errors.New("403 Forbidden: Taildrop disabled")), protocol.ReasonRefused},
		{explain(errors.New("node not found")), protocol.ReasonNotAllowed},
		{explain(errors.New("502 Bad Gateway: ")), protocol.ReasonConnection},
		{explain(errors.New("500: something else")), ""},
		{fmt.Errorf("x: %w", Stopped), protocol.ReasonStopped},
		{Disconnected, protocol.ReasonDisconnected},
		{LoggedOut, protocol.ReasonLoggedOut},
		{Canceled("another reason"), ""},
		{errBusy, protocol.SendReasonBusy},
		{errMaybeThere, protocol.SendReasonMaybeThere},
		{errNoFolder, protocol.ReasonFolderNone},
	} {
		if got := reason(c.err); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
	if err := explain(errors.New("502 Bad Gateway: /a b")); !strings.HasSuffix(err.Error(), "(502 Bad Gateway: /a b)") {
		t.Errorf("the answer is not whole: %v", err)
	}
}

// Files that still wait for their turn get the reason too.
func TestCanceledSendsHaveTheirReason(t *testing.T) {
	w := newWorld(t)
	started, goOn := w.slow()
	defer close(goOn)
	path := write(t, filepath.Join(t.TempDir(), "a.txt"), "one")
	ids := w.send(path, path)
	<-started
	w.box.CancelAll(Disconnected)
	for _, id := range ids {
		s := sent(w.until("canceled", func(v *protocol.Taildrop) bool { return sent(v, id).State == protocol.SendCanceled }), id)
		if s.Error != Disconnected.Error() || s.Reason != protocol.ReasonDisconnected {
			t.Errorf("%+v", s)
		}
	}
	if err := w.box.Retry(ids[1]); err != nil {
		t.Fatal(err)
	}
	if s := sent(w.box.View(), ids[1]); s.Reason != "" || s.Error != "" {
		t.Errorf("the old reason is still there: %+v", s)
	}
}
