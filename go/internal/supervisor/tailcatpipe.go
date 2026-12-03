package supervisor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"sync"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
)

const (
	// pipeSpare is for the start of the process.
	pipeSpare = 5 * time.Second
	// pipeGrace is for its end, a little more than it takes.
	pipeGrace = 5 * time.Second
)

// Why Pipe has no connection.
var (
	ErrPipeDown   = errors.New("the relay cannot be reached")
	ErrPipeNobody = errors.New("nobody answers through the relay")
)

// Proxy is the system's, as every process of tailsocks-cat would use it, for a
// question. It has no name and no password, and is never one of ours.
func (c *TailcatConfig) Proxy() string {
	_, proxy := c.env()
	return proxy
}

// Pipe is one connection through a relay, see cat.Pipe. Its process has no
// lock, no record and no port, and ends with the connection or with the layer.
// All of cfg's checks are the caller's. The errors have no secrets.
func (c *TailcatConfig) Pipe(ctx context.Context, r cat.PipeRequest) (net.Conn, error) {
	if err := r.Check(); err != nil {
		return nil, err
	}
	line, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(c.Program, cat.Pipe)
	cmd.Env, _ = c.env()
	var errOut limitedBuffer
	cmd.Stderr, cmd.WaitDelay = &errOut, time.Second
	proc.Detach(cmd) // without a console window
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("tailsocks-cat cannot be used: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, r.Limit+cat.PipeProbe+pipeSpare)
	defer cancel()
	kill := context.AfterFunc(ctx, func() { cmd.Process.Kill() })

	from := bufio.NewReader(out)
	var answer cat.PipeAnswer
	_, err = in.Write(append(line, '\n'))
	if err == nil {
		var b []byte
		if b, err = from.ReadBytes('\n'); err == nil {
			err = json.Unmarshal(b, &answer)
		}
	}
	late := !kill()
	if err == nil && answer.Why == "" && !late {
		here, there := net.Pipe()
		go carry(cmd, in, from, there)
		return here, nil
	}
	in.Close()
	cmd.Process.Kill()
	io.Copy(io.Discard, from)
	cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err != nil:
		return nil, fmt.Errorf("tailsocks-cat did not answer: %s", cat.Clean(errOut.String()))
	case answer.Why == cat.PipeDown:
		return nil, ErrPipeDown
	case answer.Why == cat.PipeNobody:
		return nil, ErrPipeNobody
	}
	return nil, errors.New("nobody answers through the relay, and it is not known whether it can be reached")
}

// carry is there for as long as the connection. When one side ends, so does
// the other one, and then the process.
func carry(cmd *exec.Cmd, in io.WriteCloser, out io.Reader, conn net.Conn) {
	received := make(chan struct{})
	go func() {
		defer close(received)
		io.Copy(conn, out)
		conn.Close() // which ends the other way too
	}()
	io.Copy(in, conn)
	in.Close() // this tells the process to end
	kill := time.AfterFunc(pipeGrace, func() { cmd.Process.Kill() })
	defer kill.Stop()
	<-received
	cmd.Wait()
}

// limitedBuffer keeps the beginning. A process may write from its own
// goroutine, so it has a lock.
type limitedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *limitedBuffer) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if rest := 4096 - l.b.Len(); rest > 0 {
		l.b.Write(b[:min(rest, len(b))])
	}
	return len(b), nil
}

func (l *limitedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}
