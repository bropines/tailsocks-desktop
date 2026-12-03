package server

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// hurried is the layer's side of a connection. It records how long the layer
// would let a write wait, and then lets it wait much less. Without a limit
// from the layer there is none here either.
type hurried struct {
	net.Conn
	mu     sync.Mutex
	limits []time.Duration
}

func (h *hurried) SetWriteDeadline(limit time.Time) error {
	h.mu.Lock()
	h.limits = append(h.limits, time.Until(limit))
	h.mu.Unlock()
	return h.Conn.SetWriteDeadline(time.Now().Add(200 * time.Millisecond))
}

func (h *hurried) last() time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.limits) == 0 {
		return 0
	}
	return h.limits[len(h.limits)-1]
}

// A client that asks for events and does not read them is dropped, and the end
// of the layer waits for it no longer than writeTimeout. That must not be
// shorter: a client that is only slow would miss that the layer ends on
// purpose, and start it again.
func TestClientThatDoesNotRead(t *testing.T) {
	root := tempRoot(t)
	l := start(t, root)

	// silent says hello and reads nothing after the answer. A pipe has no
	// buffer, so the next write to it waits.
	silent := func() (*hurried, net.Conn) {
		t.Helper()
		ours, theirs := net.Pipe()
		t.Cleanup(func() { theirs.Close() })
		h := &hurried{Conn: ours}
		l.s.conns.Go(func() { l.s.handle(h) })
		theirs.SetDeadline(time.Now().Add(10 * time.Second))
		p, err := json.Marshal(protocol.HelloParams{Protocol: protocol.Version, Client: "silent", Events: true})
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(protocol.Request{ID: 1, Method: protocol.MethodHello, Params: p})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := theirs.Write(append(b, '\n')); err != nil {
			t.Fatal(err)
		}
		if line, err := bufio.NewReader(theirs).ReadString('\n'); err != nil || !strings.Contains(line, `"result"`) {
			t.Fatalf("hello: %q, %v", line, err)
		}
		return h, theirs
	}
	wantLimit := func(when string, h *hurried) {
		t.Helper()
		if got := h.last(); got > 10*time.Second || got < 9*time.Second {
			t.Errorf("%s: a write may wait %v, want 10 s", when, got)
		}
	}
	// Not those after a drop: a closed pipe has another error than a socket.
	dropped := regexp.MustCompile(`client dropped: .*` + regexp.QuoteMeta(os.ErrDeadlineExceeded.Error()))
	drops := func() int { return len(dropped.FindAllString(l.log.String(), -1)) }

	// While the layer runs. Others go on.
	h, theirs := silent()
	c := connect(t, root)
	c.add("one", "")
	for end := time.Now().Add(10 * time.Second); drops() == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the client is not dropped")
		}
	}
	wantLimit("an event", h)
	// Nothing of the event has come, only the end.
	if b, err := io.ReadAll(theirs); err != nil || len(b) != 0 {
		t.Errorf("the dropped client gets %q, %v", b, err)
	}
	c.add("two", "")

	// At the end of the layer. The other client still learns of it.
	h, _ = silent()
	l.close(t)
	wantLimit("the end", h)
	if n := drops(); n != 2 {
		t.Errorf("%d clients were dropped, want 2:\n%s", n, l.log)
	}
	last := ""
	for {
		m, ok := c.read(time.Now().Add(5 * time.Second))
		if !ok {
			break
		}
		last = m.Event
	}
	if last != protocol.EventShutdown {
		t.Errorf("the last event of the other client is %q, want %q", last, protocol.EventShutdown)
	}
}
