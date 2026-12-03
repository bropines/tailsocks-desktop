package taildrop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	why "github.com/bropines/tailsocks-desktop/go/internal/reason"
)

var (
	// ErrEnded is why files were not sent when tailsocksd ended.
	ErrEnded = why.Because(protocol.ReasonEnded, errors.New("TailSocks ended before the file was sent"))

	// ErrState is wrapped by errors about what is not possible now, ErrFile
	// by those about a file that cannot be sent.
	ErrState = errors.New("not possible now")
	ErrFile  = errors.New("cannot be sent")

	errByUser = errors.New("")
	errSilent = why.Because(protocol.ReasonDeviceSilent, errors.New("the device does not answer any more"))
)

// How long nothing may move. At the end the device stores the file, and may
// first compare it with another one.
var (
	silence     = 2 * time.Minute
	lastSilence = 10 * time.Minute
)

// send is an entry of the queue. Its Sent and Speed are only right when it is
// over.
type send struct {
	protocol.Send
	Path string `json:"path"`
	// Whole: the device may have all of it, but has not said so. See busy.go.
	Whole bool `json:"whole,omitempty"`
}

func (s *send) active() bool {
	return s.State == protocol.SendQueued || s.State == protocol.SendSending
}

// transfer is the one that is being sent. It does not change the state on the
// disk all the time.
type transfer struct {
	id     string
	cancel context.CancelCauseFunc
	sent   atomic.Int64
	speed  int64 // guarded by the box's mu, like busy
	busy   bool
}

// Send puts files into the queue: all of them, or none and an error.
func (b *Box) Send(node, nodeName string, paths []string) ([]string, error) {
	sends := make([]send, 0, len(paths))
	ids := make([]string, 0, len(paths))
	for _, path := range paths {
		fi, err := Check(path)
		if err != nil {
			return nil, err
		}
		id := newID()
		ids = append(ids, id)
		sends = append(sends, send{Send: protocol.Send{
			ID: id, Node: node, NodeName: nodeName,
			Name: filepath.Base(path), Size: fi.Size(), State: protocol.SendQueued,
		}, Path: path})
	}
	if b.isClosed() {
		return nil, fmt.Errorf("%w: tailsocksd is ending", ErrState)
	}
	if err := b.change(func(s *state) { s.Sends = append(s.Sends, sends...) }); err != nil {
		b.forget(ids)
		return nil, err
	}
	b.cfg.Changed()
	b.next()
	return ids, nil
}

func (b *Box) isClosed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.closed
}

// forget drops entries that could not be written and that nobody knows yet.
func (b *Box) forget(ids []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.st.Sends = slices.DeleteFunc(b.st.Sends, func(s send) bool { return slices.Contains(ids, s.ID) })
}

// Check checks whether path can be sent as a file.
func Check(path string) (fs.FileInfo, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("%s %w: it is not a full path", path, ErrFile)
	}
	fi, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%s %w: there is no such file", path, ErrFile)
	case err != nil:
		return nil, fmt.Errorf("%s %w: %w", path, ErrFile, err)
	case fi.IsDir():
		return nil, fmt.Errorf("%s %w: it is a folder; make an archive of it and send that", path, ErrFile)
	case !fi.Mode().IsRegular(): // reading a pipe or a device may never end
		return nil, fmt.Errorf("%s %w: it is not a regular file", path, ErrFile)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%s %w: %w", path, ErrFile, err)
	}
	fi2, err := f.Stat()
	f.Close()
	if err != nil {
		return nil, fmt.Errorf("%s %w: %w", path, ErrFile, err)
	}
	return fi2, nil
}

// Retry puts a file into the queue again. The device still has what it got in
// the last hour, so only the rest is sent.
func (b *Box) Retry(id string) error {
	if b.isClosed() {
		return fmt.Errorf("%w: tailsocksd is ending", ErrState)
	}
	err := fmt.Errorf("%w: there is no such file to send", ErrState)
	werr := b.change(func(s *state) {
		n := slices.IndexFunc(s.Sends, func(s send) bool { return s.ID == id })
		if n < 0 {
			return
		}
		e := s.Sends[n]
		if e.active() || e.State == protocol.SendDone {
			err = fmt.Errorf("%w: the file is %s", ErrState, e.State)
			return
		}
		was := e.entry() // like each attempt on Android, it stays in the history
		was.ID = newID()
		e.State, e.Error, e.Reason, e.Sent, e.Speed, e.At = protocol.SendQueued, "", "", 0, 0, 0
		s.Sends = append(slices.Delete(s.Sends, n, n+1), e)
		s.keep(was)
		err = nil
	})
	if err = errors.Join(err, werr); err != nil {
		return err
	}
	b.cfg.Changed()
	b.next()
	return nil
}

// Cancel stops or drops one file. If it is already over, nothing happens.
func (b *Box) Cancel(id string) error {
	b.mu.Lock()
	if b.current != nil && b.current.id == id {
		b.current.cancel(errByUser)
		b.mu.Unlock()
		return nil // the worker records it
	}
	b.mu.Unlock()
	err := b.change(func(s *state) {
		if b.current != nil && b.current.id == id {
			b.current.cancel(errByUser) // the worker has just taken it
		}
		for n := range s.Sends {
			if s := &s.Sends[n]; s.ID == id && s.State == protocol.SendQueued {
				s.State, s.At = protocol.SendCanceled, time.Now().Unix()
			}
		}
		s.trim()
	})
	b.cfg.Changed()
	return err
}

// CancelAll stops all sends, downloads and uploads because of reason, and waits until
// they have ended, see patience. It does not wait for those that are added
// meanwhile.
func (b *Box) CancelAll(reason error) {
	limit, done := context.WithTimeout(context.Background(), patience)
	defer done()
	b.cancelAll(limit, reason)
}

func (b *Box) cancelAll(limit context.Context, reason error) {
	downloads := b.cancelDownloads(reason)
	uploads := b.cancelUploads(reason)
	id, idle := b.cancelSends(reason)
	for _, d := range downloads {
		if !ended(limit, d.over) {
			b.cfg.Logf("download %s was stopped, but still waits for the disk. It deletes its part of the file when it ends", d.ID)
		}
	}
	for _, u := range uploads {
		if !ended(limit, u.over) {
			b.cfg.Logf("upload %s was stopped, but has not ended yet, perhaps because it deletes its part of a file", u.ID)
		}
	}
	if idle == nil {
		return
	}
	if !ended(limit, idle) {
		b.cfg.Logf("send %s was stopped, but has not ended, perhaps because it waits for the disk. Other sends wait for it", id)
	}
	b.cfg.Changed()
}

// cancelSends returns the ID of the send that is being cancelled, and what
// will be closed when the worker ends. Both are empty if there is none.
func (b *Box) cancelSends(because error) (id string, idle chan struct{}) {
	b.mu.Lock()
	any := slices.ContainsFunc(b.st.Sends, func(s send) bool { return s.active() })
	b.mu.Unlock()
	if !any {
		return "", nil
	}
	// First the queue, so that nothing new begins.
	err := b.change(func(s *state) {
		for n := range s.Sends {
			if s := &s.Sends[n]; s.State == protocol.SendQueued {
				s.State, s.Error = result(because)
				s.Reason = reason(because)
				s.At = time.Now().Unix()
			}
		}
		s.trim()
	})
	if err != nil {
		b.cfg.Logf("%v", err)
	}
	b.cfg.Changed()
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.current != nil {
		b.current.cancel(because)
		id = b.current.id
	}
	return id, b.idle
}

func result(err error) (state, text string) {
	switch {
	case err == nil:
		return protocol.SendDone, ""
	case errors.Is(err, errByUser):
		return protocol.SendCanceled, ""
	case errors.As(err, new(Canceled)):
		return protocol.SendCanceled, err.Error()
	}
	return protocol.SendFailed, err.Error()
}

// Canceled is a reason for CancelAll that is not a failure.
type Canceled string

func (c Canceled) Error() string { return string(c) }

// Those that have a code, see reason.
const (
	Stopped      = Canceled("the account was stopped or restarted")
	Disconnected = Canceled("the account was disconnected")
	LoggedOut    = Canceled("the account was logged out")
)

// trim moves the oldest entries that are over to state.Past.
func (s *state) trim() {
	over := 0
	for _, e := range s.Sends {
		if !e.active() {
			over++
		}
	}
	var old []protocol.TaildropEntry
	s.Sends = slices.DeleteFunc(s.Sends, func(e send) bool {
		if e.active() || over <= maxFinished {
			return false
		}
		over--
		old = append(old, e.entry())
		return true
	})
	slices.Reverse(old)
	s.keep(old...)
}

// next starts the worker if it does not run.
func (b *Box) next() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sending {
		return
	}
	idle := make(chan struct{})
	if b.background(func() { b.sendLoop(idle) }) {
		b.sending, b.idle = true, idle
	}
}

// sendLoop sends the queue, one file after another.
func (b *Box) sendLoop(idle chan struct{}) {
	defer close(idle)
	for {
		ctx, cancel := context.WithCancelCause(b.ctx)
		var s send
		err := b.change(func(st *state) {
			n := slices.IndexFunc(st.Sends, func(s send) bool { return s.State == protocol.SendQueued })
			if n < 0 {
				b.sending = false
				return
			}
			st.Sends[n].State = protocol.SendSending
			s = st.Sends[n]
			b.current = &transfer{id: s.ID, cancel: cancel}
		})
		if s.ID == "" {
			cancel(nil)
			return
		}
		b.cfg.Changed()
		if err == nil { // else the file could be sent again after a crash
			err = b.pushPatiently(ctx, s)
		}
		cancel(nil)
		err = b.change(func(st *state) {
			sent := b.current.sent.Load()
			b.current = nil
			for n := range st.Sends {
				if e := &st.Sends[n]; e.ID == s.ID {
					e.State, e.Error = result(err)
					e.Reason = reason(err)
					e.Sent, e.Speed = sent, 0
					e.At = time.Now().Unix()
					e.Whole = e.Whole && err != nil
				}
			}
			st.trim()
		})
		if err != nil {
			b.cfg.Logf("%v", err)
		}
		b.cfg.Changed()
	}
}

// push tries once to send a file.
func (b *Box) push(ctx context.Context, s send) error {
	fi, err := Check(s.Path)
	if err != nil {
		return why.Because(protocol.ReasonFile, err)
	}
	f, err := os.Open(s.Path)
	if err != nil {
		return why.Because(protocol.ReasonFile, err)
	}
	defer f.Close()
	if fi, err = f.Stat(); err != nil {
		return why.Because(protocol.ReasonFile, err)
	}
	if ctx.Err() != nil { // the disk may have taken long
		return context.Cause(ctx)
	}
	b.mu.Lock()
	t := b.current
	whole := false
	for n := range b.st.Sends {
		if b.st.Sends[n].ID == s.ID {
			whole = b.st.Sends[n].Whole
			b.st.Sends[n].Size = fi.Size() // it may have changed in the queue
		}
	}
	b.mu.Unlock()

	t.sent.Store(0) // of an attempt that was refused
	if fi.Size() == 0 {
		if err := b.setWhole(s.ID, true); err != nil {
			return err
		}
	}
	began := time.Now()
	var moved atomic.Int64 // the time of the last read
	moved.Store(time.Now().UnixNano())
	in := &source{f: f, path: s.Path, fi: fi, left: fi.Size(), last: func() error { return b.setWhole(s.ID, true) }, read: func(n int) {
		t.sent.Add(int64(n))
		moved.Store(time.Now().UnixNano())
	}}
	watched := make(chan struct{})
	stop := make(chan struct{})
	go func() {
		defer close(watched)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		last, before := int64(0), time.Now()
		for {
			select {
			case <-stop:
				return
			case now := <-tick.C:
				sent := t.sent.Load()
				limit := silence
				if sent == fi.Size() {
					limit = lastSilence
				}
				if now.Sub(time.Unix(0, moved.Load())) > limit {
					t.cancel(errSilent)
				}
				if sent != last && now.Sub(began) > 2*time.Second {
					b.setBusy(false) // a refusal comes at once, so it is taken now
				}
				b.mu.Lock()
				old := t.speed
				t.speed = speed(old, sent-last, now.Sub(before))
				if sent == last && t.speed < 1024 {
					t.speed = 0
				}
				changed := sent != last || t.speed != old
				b.mu.Unlock()
				last, before = sent, now
				if changed {
					b.cfg.Changed()
				}
			}
		}
	}()
	err = b.cfg.Push(ctx, s.Node, fi.Size(), s.Name, in)
	in.stop()
	close(stop)
	<-watched
	if isBusy(err) { // the device has taken nothing of this attempt
		t.sent.Store(0)
		if werr := b.setWhole(s.ID, whole); werr != nil {
			return werr
		}
		if ctx.Err() == nil {
			return err
		}
	} else if err != nil {
		b.mu.Lock()
		b.broke = time.Now()
		b.mu.Unlock()
	}
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return context.Cause(ctx)
	case in.failed() != nil: // what the HTTP client makes of it says less
		return in.failed()
	}
	return explain(err)
}

// explain adds what the answers of the other device mean.
func explain(err error) error {
	for text, m := range map[string]struct{ code, meaning string }{
		"invalid filename":  {protocol.ReasonFileName, "the device does not accept this file name; rename the file"},
		"Taildrop disabled": {protocol.ReasonRefused, "the device does not accept files from you, or its Taildrop is off"},
		"node not found":    {protocol.ReasonNotAllowed, "files cannot be sent to this device"},
		"502 Bad Gateway":   {protocol.ReasonConnection, "the connection to the device broke, or there is none"},
	} {
		if strings.Contains(err.Error(), text) {
			return why.Because(m.code, fmt.Errorf("%s (%w)", m.meaning, err))
		}
	}
	return err
}

// source reads the file and makes sure that it stays the same. It looks again
// before it gives away the last bytes, because with those the device would
// have the whole file. It may be read after an error, but only one goroutine
// at a time reads it.
type source struct {
	mu      sync.Mutex
	stopped bool
	f       *os.File
	path    string
	fi      fs.FileInfo
	left    int64
	read    func(n int)
	last    func() error // before the last bytes are given away
	err     atomic.Pointer[error]
}

func (s *source) failed() error {
	if err := s.err.Load(); err != nil {
		return *err
	}
	return nil
}

// stop makes sure that nothing is read any more. The HTTP client may still
// read after an early answer.
func (s *source) stop() {
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
}

func (s *source) Read(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return 0, fs.ErrClosed
	}
	if err := s.failed(); err != nil {
		return 0, err
	}
	if s.left == 0 {
		return 0, io.EOF
	}
	n, err := s.f.Read(p[:min(int64(len(p)), s.left)])
	s.left -= int64(n)
	if err == io.EOF {
		err = fileChanged("the file became shorter while it was being sent")
	}
	if err == nil && s.left == 0 {
		if err = s.changed(); err == nil {
			err = s.last()
		}
	}
	if err != nil {
		s.err.Store(&err)
		return 0, err
	}
	s.read(n)
	return n, nil
}

func (s *source) changed() error {
	fi, err := os.Stat(s.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fileChanged("the file was deleted or moved while it was being sent")
	case err != nil:
		return err
	case !os.SameFile(fi, s.fi) || fi.Size() != s.fi.Size() || !fi.ModTime().Equal(s.fi.ModTime()):
		return fileChanged("the file was changed while it was being sent")
	}
	return nil
}

func fileChanged(text string) error { return why.Because(protocol.ReasonFileChanged, errors.New(text)) }
