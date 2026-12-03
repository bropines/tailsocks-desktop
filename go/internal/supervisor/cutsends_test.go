package supervisor

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrop"
)

// A disconnect and a logout give a send that they cut the time to close its
// connection, as a stop does, and wait for nothing else. taildrop's own tests
// have the times; here they are its real two seconds.
func TestCutSends(t *testing.T) {
	integ.Need(t)
	started := make(chan struct{}, 1)
	i := testInstance(t)
	downloads := t.TempDir()
	i.drop = taildrop.Open(taildrop.Config{
		Dir: i.cfg.Dir(i.acc.ID), ID: i.acc.ID, Name: "a",
		Downloads: func() (string, error) { return downloads, nil },
		Push: func(ctx context.Context, _ string, _ int64, _ string, r io.Reader) error {
			if _, err := r.Read(make([]byte, 1)); err != nil {
				return err
			}
			started <- struct{}{}
			<-ctx.Done()
			return ctx.Err()
		},
		NodeName: func(string) string { return "" },
		Changed:  func() {},
		Logf:     t.Logf,
	})
	t.Cleanup(i.drop.Close)
	took := func(reason taildrop.Canceled) time.Duration {
		began := time.Now()
		i.cutSends(reason)
		return time.Since(began)
	}
	if d := took(becauseDisconnected); d > time.Second {
		t.Errorf("without a send it took %v", d)
	}

	file := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(file, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := i.drop.Send("n1", "phone", []string{file}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("the send never began")
	}
	if d := took(becauseLoggedOut); d < 1500*time.Millisecond || d > 5*time.Second {
		t.Errorf("after a send that was cut it took %v, want about 2 seconds", d)
	}
	sends := i.drop.View().Sends
	if len(sends) != 1 || sends[0].State != protocol.SendCanceled || sends[0].Error != string(becauseLoggedOut) {
		t.Errorf("the send is %+v", sends)
	}
	if d := took(becauseDisconnected); d > time.Second {
		t.Errorf("the second time it took %v", d)
	}
}
