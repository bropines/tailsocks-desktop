package proc

import (
	"errors"
	"testing"
	"time"
)

func TestStartedAt(t *testing.T) {
	_, id := startChild(t)
	at, err := id.StartedAt()
	if d := time.Since(at).Abs(); err != nil || d > time.Minute {
		t.Errorf("it has just started, not %v ago: %v", d, err)
	}

	stat := func() ([]byte, error) { return []byte("cpu  1 2 3\nbtime 1800000000\nprocesses 9\n"), nil }
	for goos, started := range map[string]string{
		"darwin": "1800000010.000123", "windows": "1800000010000000000", "linux": "1099",
	} {
		if at, err := startedAt(goos, started, stat); err != nil || at.Unix() != 1800000010 {
			t.Errorf("%s: %v, %v", goos, at, err)
		}
	}
	none := func() ([]byte, error) { return nil, errors.New("no file") }
	empty := func() ([]byte, error) { return []byte("cpu  1 2 3\n"), nil }
	for _, tt := range []struct {
		goos, started string
		stat          func() ([]byte, error)
	}{
		{"linux", "1099", none}, {"linux", "1099", empty}, {"linux", "", stat},
		{"darwin", "x", stat}, {"plan9", "1", stat},
	} {
		if at, err := startedAt(tt.goos, tt.started, tt.stat); err == nil {
			t.Errorf("%s, %q: %v without an error", tt.goos, tt.started, at)
		}
	}
}
