package reason

import (
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestBecause(t *testing.T) {
	plain := errors.New("the port 1055 is in use")
	port := Because(protocol.ReasonPort, plain)
	full := &fs.PathError{Op: "write", Path: "/home/me/a b.txt", Err: fullDisk}
	for _, c := range []struct {
		err  error
		want string
	}{
		{nil, ""},
		{plain, ""},
		{port, protocol.ReasonPort},
		{fmt.Errorf("gave up after 3 attempts: %w", port), protocol.ReasonPort},
		{errors.Join(errors.New("another"), port), protocol.ReasonPort},
		{Because(protocol.ReasonByeDPI, fmt.Errorf("ByeDPI: %w", port)), protocol.ReasonPort},
		{full, protocol.ReasonDisk},
		{Because(protocol.ReasonClosing, fmt.Errorf("it does not start: %w", full)), protocol.ReasonDisk},
		{fmt.Errorf("only its words: %v", port), ""},
	} {
		if got := Of(c.err); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
	if Because(protocol.ReasonPort, nil) != nil {
		t.Error("no error has become one")
	}
	if port.Error() != plain.Error() || !errors.Is(port, plain) || Because(protocol.ReasonFile, full).Error() != full.Error() {
		t.Error("the words or the cause have changed")
	}
}
