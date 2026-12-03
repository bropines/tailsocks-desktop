package supervisor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"tailscale.com/drive/driveimpl"
)

// shareServer serves files to tailscaled until end.
//
// Closing a server is not enough to end what it does. http.Server.Close ends
// the connections, but not the requests: copying, moving and deleting go on.
// It also closes the listener first, and on Windows closing a pipe can take
// seconds or never end (patch 98). So:
//
//   - ctx ends first. Then nothing new begins in the folders, see
//     sharedfs.Keep.Dir, and no request gets in.
//   - Then the connections end, and only then the listener.
//   - idle says that no request runs any more. One can take as long as the
//     system needs for what it is just doing, such as a lost network drive.
type shareServer struct {
	files *driveimpl.FileServer
	http  *http.Server
	// served is the path for each name, also for those that are just being
	// added. It is never changed, only replaced.
	served atomic.Pointer[map[string]string]

	ctx    context.Context // of everything that requests do
	cancel context.CancelFunc
	ending sync.Once

	mu       sync.Mutex // for a moment only
	conns    map[net.Conn]struct{}
	requests int
	ended    bool

	idle   chan struct{} // closed when it has ended and no request runs
	closed chan struct{} // closed when Serve has ended
	gone   chan struct{} // closed when all has ended
	// late: gone took too long, and the user knows.
	late atomic.Bool
}

// newShareServer serves until end or an error, which failed gets.
func newShareServer(ln net.Listener, failed func(error)) (*shareServer, error) {
	files, err := driveimpl.NewFileServerOn(ln)
	if err != nil {
		return nil, err
	}
	s := &shareServer{
		files: files, conns: map[net.Conn]struct{}{},
		idle: make(chan struct{}), closed: make(chan struct{}), gone: make(chan struct{}),
	}
	s.served.Store(&map[string]string{})
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.http = &http.Server{Handler: s, ConnState: s.connState, ErrorLog: log.New(io.Discard, "", 0)}
	go func() {
		err := s.http.Serve(ln)
		close(s.closed)
		if !s.hasEnded() {
			s.end()
			failed(err)
		}
	}()
	return s, nil
}

const connWait = time.Second

// end ends all access at once. It waits for nothing, and can be called at any
// time.
func (s *shareServer) end() {
	s.cancel()
	s.ending.Do(func() {
		s.mu.Lock()
		s.ended = true
		if s.requests == 0 {
			close(s.idle)
		}
		var conns sync.WaitGroup
		for c := range s.conns {
			conns.Go(func() { c.Close() })
		}
		s.mu.Unlock()
		go func() {
			closed := make(chan struct{})
			go func() {
				conns.Wait()
				close(closed)
			}()
			select {
			case <-closed:
			case <-time.After(connWait): // the listener must close all the same
			}
			s.http.Close()
			<-s.closed
			<-s.idle
			close(s.gone)
		}()
	})
}

func (s *shareServer) hasEnded() bool { return s.ctx.Err() != nil }

// serves says whether the server has this name, or is just getting it.
func (s *shareServer) serves(name string) bool {
	_, found := (*s.served.Load())[name]
	return found
}

func (s *shareServer) connState(c net.Conn, state http.ConnState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch state {
	case http.StateNew:
		s.conns[c] = struct{}{}
		if s.ended {
			go c.Close()
		}
	case http.StateClosed, http.StateHijacked:
		delete(s.conns, c)
	}
}

func (s *shareServer) begin() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ended {
		s.requests++
	}
	return !s.ended
}

func (s *shareServer) done() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests--
	if s.ended && s.requests == 0 {
		close(s.idle)
	}
}

func (s *shareServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.begin() {
		panic(http.ErrAbortHandler)
	}
	defer s.done()
	if limitXML(w, r) {
		s.files.ServeHTTP(w, r)
	}
	if s.hasEnded() {
		// A list can be incomplete, and must not look like a whole one. A
		// client could delete what is not in it.
		panic(http.ErrAbortHandler)
	}
}

// xmlMost is far more than any client sends. The WebDAV server reads all of
// these bodies into memory, several times as large, and any device that may
// read can send one. A file (PUT) can have any size: it is never in memory.
const (
	xmlMost  = 1 << 20
	restMost = 16 << 20
)

func limitXML(w http.ResponseWriter, r *http.Request) bool {
	switch r.Method {
	case "PROPFIND", "PROPPATCH", "LOCK":
	default:
		return true
	}
	// tailscaled can send one without its length.
	var body []byte
	err := errors.New("it is too long")
	if r.ContentLength <= xmlMost {
		body, err = io.ReadAll(io.LimitReader(r.Body, xmlMost+1))
	}
	if err == nil && len(body) <= xmlMost {
		r.Body = io.NopCloser(bytes.NewReader(body))
		return true
	}
	// A client that still sends would only see that the connection has ended.
	// So the rest is read too, up to a limit, but nobody keeps it.
	io.CopyN(io.Discard, r.Body, restMost)
	w.Header().Set("Connection", "close")
	if err != nil && r.ContentLength <= xmlMost {
		http.Error(w, "the request could not be read", http.StatusBadRequest)
		return false
	}
	text := fmt.Sprintf("the XML of %s can have at most %d bytes", r.Method, xmlMost)
	http.Error(w, text, http.StatusRequestEntityTooLarge)
	return false
}
