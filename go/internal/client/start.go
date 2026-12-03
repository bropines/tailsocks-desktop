package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
)

const startTimeout = 20 * time.Second

// Start connects to the layer. If there is none, it starts one, which goes on
// running after this program.
func Start(ctx context.Context, o Options) (*Client, error) {
	limited, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	var l *layer
	for {
		// Look at the process before connecting. Another program may have
		// started its layer first, so that ours ended. Then this connects to
		// the other one, and only if it cannot is our layer's end an error.
		ended := l.hasEnded()
		c, err := Connect(limited, o)
		switch {
		case err == nil:
			return c, nil
		case errors.Is(err, ErrLost): // a layer that is ending
		case !errors.Is(err, ErrNotRunning):
			return nil, err
		case ended:
			return nil, l.reason()
		case l == nil:
			if l, err = launch(o); err != nil {
				return nil, err
			}
		}
		select {
		case <-limited.Done():
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("the TailSocks layer does not get ready: %w", err)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// layer is a tailsocksd that this program started.
type layer struct {
	ended chan struct{}
	// Valid after ended.
	err    error
	stderr bytes.Buffer
}

// launch starts the layer without waiting for it. --background sends its log
// to a file, but the error that ends it goes to stderr as well: without it
// nobody could say why there is no layer.
func launch(o Options) (*layer, error) {
	root, err := o.root()
	if err != nil {
		return nil, err
	}
	program, err := filepath.Abs(o.Program)
	if err != nil {
		return nil, err
	}
	l := &layer{ended: make(chan struct{})}
	// The time lets the layer see that the user ended TailSocks after this
	// moment, while it waited for the folder.
	c := exec.Command(program, "--root", root, "--background", "--spawned", strconv.FormatInt(time.Now().UnixNano(), 10))
	c.Dir = filepath.Dir(program) // do not keep the caller's folder in use
	c.Stderr = &l.stderr
	proc.Detach(c)
	if err := c.Start(); err != nil {
		return nil, fmt.Errorf("cannot start the TailSocks layer: %w", err)
	}
	go func() { // collects it, so that it does not stay as a zombie
		l.err = c.Wait()
		close(l.ended)
	}()
	return l, nil
}

func (l *layer) hasEnded() bool {
	if l == nil {
		return false
	}
	select {
	case <-l.ended:
		return true
	default:
		return false
	}
}

func (l *layer) reason() error {
	how := "without an error"
	if l.err != nil {
		how = l.err.Error()
	}
	return fmt.Errorf("the TailSocks layer ended (%s): %s", how, bytes.TrimSpace(l.stderr.Bytes()))
}
