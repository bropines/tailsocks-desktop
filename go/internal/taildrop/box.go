// Package taildrop receives and sends one account's files.
//
// tailscaled writes what it receives into a private folder of the account, and
// this package moves it on to the user's folder. So tailscaled can receive
// while tailsocksd does not run, the user's folder can be missing or full, and
// it can change without a restart. tailscaled could write there itself, but
// then nobody would mark a file that came without tailsocksd. Also, it would
// not replace its own files, but could replace those of another account or
// program.
package taildrop

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	why "github.com/bropines/tailsocks-desktop/go/internal/reason"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
)

const (
	formatVersion = 1
	maxReceived   = 50  // entries that stay in the list, see also history.go
	maxFinished   = 200 // "tailsocks send" waits for many files
)

// Incoming is the private folder that tailscaled receives into. dir is the
// account's folder.
func Incoming(dir string) string { return filepath.Join(dir, "incoming") }

type Config struct {
	Dir       string // the account's folder
	ID, Name  string // of the account; the name is only used the first time
	Downloads func() (string, error)
	// Push sends size bytes of r to a node through tailscaled.
	Push     func(ctx context.Context, node string, size int64, name string, r io.Reader) error
	NodeName func(id string) string // "" if it is not known
	Changed  func()
	Logf     func(format string, a ...any)
	// Open begins to download a shared file, see download.go. size is -1 if
	// it is not known.
	Open func(ctx context.Context, path []string) (body io.ReadCloser, size int64, err error)
	// Walk lists a shared folder, see downloadtree.go.
	Walk func(ctx context.Context, path []string) (*taildrive.Tree, error)
	// Share connects to the shares of other devices for uploads, see
	// upload.go. Without it nothing can be uploaded.
	Share func(ctx context.Context) (Share, error)
}

// Box is an account's inbox and outbox. No function of Config is called with
// a lock of the box.
type Box struct {
	cfg    Config
	ctx    context.Context
	cancel context.CancelFunc
	work   sync.WaitGroup
	moving sync.Mutex // one collect at a time
	disk   sync.Mutex // taken before mu: the file gets the changes in their order

	mu      sync.Mutex
	st      state
	broken  error // taildrop.json cannot be read, so it must not be replaced
	closed  bool
	sealed  bool // set at the end of Close, see seal
	problem error
	waiting int

	// Receiving.
	kicked, collecting bool
	failures           int
	retryAt            time.Time
	retry              *time.Timer
	incoming           map[string]*incoming
	watching           bool

	senders senders

	// Sending.
	sending  bool          // the worker runs
	idle     chan struct{} // closed when it ends
	current  *transfer
	broke    time.Time // when a transfer was last broken off
	outgoing map[target]outgoing

	downloads downloads // see download.go
	uploads   uploads   // see upload.go
}

// state is taildrop.json.
type state struct {
	Version int `json:"version"`
	// Folder is the one that the user chose, or "" for Own. Own is fixed the
	// first time, so a new name of the account does not move it.
	Folder   string                  `json:"folder,omitempty"`
	Own      string                  `json:"own"`
	Moves    []move                  `json:"moves,omitempty"`
	Received []protocol.ReceivedFile `json:"received,omitempty"`
	Sends    []send                  `json:"sends,omitempty"`
	// Past has what has no place in these two lists any more, see history.go.
	Past []protocol.TaildropEntry `json:"past,omitempty"`
	// Downloads is the folder that the user chose for Taildrive, or "" for
	// the one above. AtOnce is how many downloads may run, or 0 for the
	// default.
	Downloads string `json:"downloads,omitempty"`
	AtOnce    int    `json:"at_once,omitempty"`
}

func (s *state) folder() string {
	if s.Folder != "" {
		return s.Folder
	}
	return s.Own
}

var errNoFolder = why.Because(protocol.ReasonFolderNone, errors.New("the downloads folder is not known, choose a folder"))

// Open reads the account's taildrop.json. An error is only shown: without
// Taildrop the account still works.
func Open(cfg Config) *Box {
	b := &Box{cfg: cfg, incoming: map[string]*incoming{}}
	b.remember()
	b.ctx, b.cancel = context.WithCancel(context.Background())
	b.deleteParts()
	data, err := os.ReadFile(b.file())
	switch {
	case errors.Is(err, fs.ErrNotExist):
		b.st.Version = formatVersion
	case err != nil:
		b.broken = err
	default:
		if err := json.Unmarshal(data, &b.st); err != nil {
			b.broken = fmt.Errorf("%s: %w", b.file(), err)
		} else if b.st.Version != formatVersion {
			b.broken = fmt.Errorf("%s has format %d, this version reads %d", b.file(), b.st.Version, formatVersion)
		}
	}
	if b.broken != nil {
		cfg.Logf("%v", b.broken)
		b.st = state{}
		return b
	}
	changed := false
	if b.st.Own == "" {
		if d, err := cfg.Downloads(); err != nil {
			b.problem = fmt.Errorf("%w: %w", errNoFolder, err)
		} else {
			b.st.Own, changed = filepath.Join(d, "TailSocks", folderName(cfg.Name, cfg.ID)), true
		}
	}
	for n := range b.st.Sends {
		if s := &b.st.Sends[n]; s.active() {
			s.State, s.Error, s.Reason, changed = protocol.SendFailed, ErrEnded.Error(), reason(ErrEnded), true
			s.At = time.Now().Unix() // nobody knows when it ended
		}
	}
	if changed {
		err := os.MkdirAll(cfg.Dir, 0o700)
		if err == nil {
			err = b.change(nil)
		}
		if err != nil {
			b.problem = err
		}
	}
	return b
}

func (b *Box) file() string { return filepath.Join(b.cfg.Dir, "taildrop.json") }

// change changes the state and writes it. If writing fails, the change stays
// in memory.
func (b *Box) change(f func(s *state)) error {
	b.disk.Lock()
	defer b.disk.Unlock()
	b.mu.Lock()
	err := b.broken
	if b.sealed {
		err = errSealed
	}
	var data []byte
	if err == nil {
		if f != nil {
			f(&b.st)
		}
		data, err = json.MarshalIndent(b.st, "", "  ")
	}
	b.mu.Unlock()
	if err != nil {
		return err
	}
	return account.WriteFile(b.file(), data)
}

// View is a copy.
func (b *Box) View() *protocol.Taildrop {
	b.mu.Lock()
	defer b.mu.Unlock()
	v := &protocol.Taildrop{
		Folder: b.st.folder(), OwnFolder: b.st.Folder == "",
		Waiting:  b.waiting,
		Received: slices.Clone(b.st.Received),
	}
	problem := b.problem
	if b.broken != nil {
		problem = why.Because(protocol.ReasonFileList, b.broken)
	}
	if problem != nil {
		v.Problem, v.ProblemCode = problem.Error(), why.Of(problem)
	}
	for _, f := range b.incoming {
		v.Incoming = append(v.Incoming, f.IncomingFile)
	}
	slices.SortFunc(v.Incoming, func(a, b protocol.IncomingFile) int {
		return strings.Compare(a.Name+"\x00"+a.From, b.Name+"\x00"+b.From)
	})
	for _, s := range b.st.Sends {
		if b.current != nil && b.current.id == s.ID {
			s.Sent, s.Speed, s.Busy = b.current.sent.Load(), b.current.speed, b.current.busy
		}
		v.Sends = append(v.Sends, s.shown())
	}
	return v
}

// SetFolder changes where received files go, "" for the account's own folder.
func (b *Box) SetFolder(folder string) error {
	if folder != "" {
		folder = filepath.Clean(folder)
		if err := writable(folder); err != nil {
			return err
		}
	}
	if err := b.change(func(s *state) { s.Folder = folder }); err != nil {
		return err
	}
	b.cfg.Changed()
	b.Save()
	return nil
}

// writable makes sure that files can be made in the folder.
func writable(folder string) error {
	if !filepath.IsAbs(folder) {
		return fmt.Errorf("%s is not a full path", folder)
	}
	if err := isFolder(folder); err != nil {
		return err
	}
	f, err := os.CreateTemp(folder, ".tailsocks-*.part")
	if err != nil {
		return err
	}
	return errors.Join(f.Close(), os.Remove(f.Name()))
}

func isFolder(path string) error {
	fi, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		err = fmt.Errorf("the folder %s is missing", path)
	} else if err == nil && !fi.IsDir() {
		err = fmt.Errorf("%s is not a folder", path)
	}
	return why.Because(protocol.ReasonFolder, err)
}

// The user's folders can be on a disk that answers late or never, such as one
// in the network, and nothing can interrupt a worker that waits for it. A
// stop of the account must not wait for that. So everything is cancelled, and
// then waited for only for this long. It is longer than closing, so a
// transfer whose worker has not ended had that time too.
//
// A worker that ends later cleans up its own part of a file, whose name
// nobody else uses, and gives no file its final name any more (publish). Only
// a rename that the system had already begun can still take effect. Until it
// ends, the worker keeps its place, so there are never more than without
// this: a late download is one of loadAtOnce, and a late send holds up the
// queue. After Close it records nothing, see seal.
var patience = 5 * time.Second

// ended waits until over is closed, or limit is done.
func ended(limit context.Context, over <-chan struct{}) bool {
	select {
	case <-over:
		return true
	case <-limit.Done():
	}
	select { // both may be true
	case <-over:
		return true
	default:
		return false
	}
}

var errSealed = fmt.Errorf("%w: tailsocksd is ending", ErrState)

// seal ends all writing into the account's folder: after Close it can be
// another Box's, or be deleted. It waits only for a write there.
func (b *Box) seal() {
	b.disk.Lock()
	defer b.disk.Unlock()
	b.downloads.partsMu.Lock()
	defer b.downloads.partsMu.Unlock()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sealed = true
}

func (b *Box) isSealed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sealed
}

// Close ends all work when tailsocksd ends, see patience. The next one shows
// what was not sent as failed, and saves what still waits.
func (b *Box) Close() {
	b.mu.Lock()
	b.closed = true
	if b.retry != nil {
		b.retry.Stop()
	}
	b.mu.Unlock()
	limit, done := context.WithTimeout(context.Background(), patience)
	defer done()
	b.cancelAll(limit, ErrEnded)
	b.cancel()
	over := make(chan struct{})
	go func() {
		b.work.Wait() // nothing is added to it any more
		close(over)
	}()
	if !ended(limit, over) {
		b.cfg.Logf("files: a disk does not answer, so not all work has ended. What ends later records nothing")
	}
	b.seal()
}

// background runs f, unless the box is closed. It needs mu.
func (b *Box) background(f func()) bool {
	if !b.closed {
		b.work.Go(f)
	}
	return !b.closed
}

func newID() string { return rand.Text()[:12] }
