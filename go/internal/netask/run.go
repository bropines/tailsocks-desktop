package netask

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// limited keeps up to MaxLine bytes and one more, which shows that there was
// too much.
type limited struct{ b []byte }

func (l *limited) Write(p []byte) (int, error) {
	if room := MaxLine + 1 - len(l.b); room > 0 {
		l.b = append(l.b, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

// Run is for the service. It starts the program, writes the question, and
// returns what it wrote back once it has ended: after this none of it runs.
// Its input stays open until then, and the program ends when it closes, so
// it does not outlive the service. The context of c must have a limit.
func Run(c *exec.Cmd, question []byte) ([]byte, error) {
	var out, errOut limited
	c.Stdout, c.Stderr = &out, &errOut
	c.WaitDelay = time.Second
	in, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		in.Close()
		return nil, err
	}
	_, werr := in.Write(question) // it fits into the pipe, so this does not wait
	if err := c.Wait(); err != nil {
		return nil, fmt.Errorf("%w: %.200q", err, errOut.b)
	}
	if werr != nil {
		return nil, fmt.Errorf("the question could not be written: %w", werr)
	}
	return out.b, nil
}

// ReadQuestion is for the program: it reads the first line of in, and calls
// gone when in ends after it. That happens when the service has ended.
func ReadQuestion(in io.Reader, gone func()) (Question, error) {
	r := bufio.NewReaderSize(in, MaxLine)
	line, err := r.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		return Question{}, errors.New("the question is too long")
	}
	if err != nil {
		return Question{}, fmt.Errorf("no question arrived: %w", err)
	}
	q, err := ParseQuestion(line)
	if err != nil {
		return Question{}, err
	}
	go func() {
		io.Copy(io.Discard, r)
		gone()
	}()
	return q, nil
}
