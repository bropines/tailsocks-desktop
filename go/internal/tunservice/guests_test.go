package tunservice

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// wire is a connection whose user the system knows.
type wire struct {
	net.Conn
	peer Peer
}

// serveTwo serves one listener for everybody and one for administrators.
func serveTwo(s *Service) (users, admins *pipes, end func()) {
	listener := func() *pipes {
		return &pipes{conns: make(chan net.Conn), fail: make(chan error), done: make(chan struct{})}
	}
	users, admins = listener(), listener()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		s.ServeAll(func(c net.Conn) (Peer, error) { return c.(wire).peer, nil }, admins, users)
	}()
	return users, admins, func() {
		users.Close()
		admins.Close()
		<-ended
	}
}

func connect(ln *pipes, p Peer) net.Conn {
	client, server := net.Pipe()
	ln.conns <- wire{server, p}
	return client
}

func call(t *testing.T, ln *pipes, p Peer, r Request) {
	t.Helper()
	if resp, err := Call(connect(ln, p), r); err != nil || resp.Error != nil {
		t.Errorf("%s by %+v: %v, %v", r.Method, p, resp.Error, err)
	}
}

// Connections that send nothing must not keep others waiting: not the owner,
// and least of all root and our tailscaled.
func TestOpenConnections(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFake()
		s := protected(t, t.TempDir(), f)
		users, admins, end := serveTwo(s)
		defer end()
		// hold opens one and leaves it open. busy is the service's answer.
		hold := func(ln *pipes, p Peer) (busy bool) {
			t.Helper()
			c := connect(ln, p)
			c.SetReadDeadline(time.Now().Add(time.Millisecond))
			line, err := bufio.NewReader(c).ReadString('\n')
			if err == nil && !strings.Contains(line, `"code":"`+CodeBusy+`"`) {
				t.Fatalf("an answer without a request: %s", line)
			}
			if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
				t.Fatalf("the connection was closed without a reason: %v", err)
			}
			return err == nil
		}
		for n := range maxPerUser {
			if hold(users, ben) {
				t.Fatalf("connection %d of one user was refused", n+1)
			}
		}
		if !hold(users, ben) {
			t.Error("one user has more connections than the limit")
		}
		// The same person with many other numbers.
		for n := range maxUsers - maxPerUser {
			if hold(users, Peer{ID: fmt.Sprint(100000 + n)}) {
				t.Fatalf("user %d was refused", n+1)
			}
		}
		if !hold(users, Peer{ID: "200000"}) {
			t.Error("all users together have more connections than the limit")
		}

		call(t, users, ann, Request{Method: MethodStatus}) // the owner
		call(t, admins, root, Request{Method: MethodStatus})
		no := false
		call(t, admins, f.tailscaled(), Request{Method: MethodExitNode, Selected: &no})
		wantBlock(t, s, f, false)
		// The owner has a limit too, and it is the owner's alone.
		for n := range maxPerUser {
			if hold(users, ann) {
				t.Fatalf("the owner's connection %d was refused", n+1)
			}
		}
		if !hold(users, ann) {
			t.Error("the owner has no limit")
		}
		for range 2 * maxPerUser {
			if hold(admins, root) {
				t.Fatal("root was refused")
			}
		}
		call(t, admins, root, Request{Method: MethodStatus})

		// All of them end by themselves, and then there is room again. Here the
		// answer waits for a reader that does not come, so it takes twice as long.
		time.Sleep(2*ioTimeout + time.Second)
		s.guests.mu.Lock()
		if len(s.guests.by) != 0 || s.guests.total != 0 {
			t.Errorf("after the time limit %d users still count, %d in all", len(s.guests.by), s.guests.total)
		}
		s.guests.mu.Unlock()
		call(t, users, ann, Request{Method: MethodOff})
		call(t, users, ben, Request{Method: MethodStatus})
	})
}

// Requests of users that wait for an operation queue up before it, so that an
// administrator does not stand behind all of them. This uses real time, as
// waiting for a lock does not move the time of synctest.
func TestAdministratorsDoNotQueue(t *testing.T) {
	s := open(t, t.TempDir(), newFake())
	ok(t, s.Take(root, "1000"))
	users, admins, end := serveTwo(s)
	defer end()
	s.turn.Lock() // another user's request is at work
	done := make(chan error, 1)
	go func() {
		resp, err := Call(connect(users, ann), Request{Method: MethodOff})
		if err == nil && resp.Error != nil {
			err = resp.Error
		}
		done <- err
	}()
	call(t, users, ben, Request{Method: MethodStatus})
	call(t, admins, root, Request{Method: MethodTake, User: "1000"})
	select {
	case err := <-done:
		t.Errorf("a user's request did not wait for its turn: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	s.turn.Unlock()
	if err := <-done; err != nil {
		t.Errorf("off: %v", err)
	}
}

// A service that refuses a call closes it before it reads the request.
func TestCallReadsARefusal(t *testing.T) {
	client, server := net.Pipe()
	go func(server net.Conn) { // its own: the variable is used again below
		respond(server, time.Second, Response{Error: failed(CodeBusy, "later")})
		server.Close()
	}(server)
	resp, err := Call(deaf{client}, Request{Method: MethodStatus})
	if err != nil || resp.Error == nil || resp.Error.Code != CodeBusy {
		t.Errorf("%+v, %v", resp, err)
	}
	// CONTROL: without an answer the reason is why the request was not sent.
	client, server = net.Pipe()
	server.Close()
	if _, err := Call(deaf{client}, Request{Method: MethodStatus}); err == nil || !strings.Contains(err.Error(), "nobody reads") {
		t.Errorf("without an answer: %v", err)
	}
}

// deaf is a connection whose other end does not read.
type deaf struct{ net.Conn }

func (deaf) Write([]byte) (int, error) { return 0, errors.New("nobody reads") }
