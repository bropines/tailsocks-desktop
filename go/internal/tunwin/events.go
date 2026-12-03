package tunwin

import (
	"errors"
	"io/fs"
	"strings"
	"time"
)

// The service writes to service.log, which only administrators can read. If
// it ends without having that file, the reason goes to Windows' event log
// instead, as one entry. Nothing else goes there, since every user can read
// it: later errors can name the paths of other users' programs, but these
// only name the service's own folders, and the SID of who could change them.

const (
	eventGrace = 5 * time.Second // what an entry may take
	eventLimit = 2000            // bytes; Windows takes 31839 characters
)

// Explain runs serve and returns its error. serve calls logged when it has
// its own log, and from then on it must write its errors there itself. An
// error before that goes to write. An entry that fails or hangs
// changes nothing: there is nowhere left to say so, and the service must end.
func Explain(serve func(logged func()) error, write func(text string) error) error {
	known := false
	err := serve(func() { known = true })
	if err == nil || known {
		return err
	}
	text := "The TUN service ended: " + err.Error()
	if len(text) > eventLimit {
		text = strings.ToValidUTF8(text[:eventLimit], "") + "…"
	}
	Tell(write, text)
	return err
}

// Tell writes one entry and waits for it at most eventGrace. It is also for
// the end after a panic, see tunservice.Panicked.
func Tell(write func(text string) error, text string) {
	// Windows refuses a text with a zero byte.
	text = strings.ReplaceAll(text, "\x00", "?")
	done := make(chan struct{})
	go func() {
		defer close(done)
		write(text)
	}()
	select {
	case <-done:
	case <-time.After(eventGrace):
	}
}

// setEventSource adds or removes the event source, also if it was already
// there or gone. What a failed add has left is replaced by the next one.
func setEventSource(on bool, add, remove func() error) error {
	if err := remove(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if !on {
		return nil
	}
	return add()
}
