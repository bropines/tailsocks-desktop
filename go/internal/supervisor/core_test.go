package supervisor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeProgram(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
}

// The same program is the same content, wherever the file is and whenever it
// was written.
func TestCore(t *testing.T) {
	dir := t.TempDir()
	here, copied := filepath.Join(dir, "tailscaled"), filepath.Join(t.TempDir(), "another name")
	writeProgram(t, here, "the program")
	writeProgram(t, copied, "the program")
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(copied, later, later); err != nil {
		t.Fatal(err)
	}
	c, other := &Config{Tailscaled: here}, &Config{Tailscaled: copied}
	first, err := c.core()
	if err != nil || len(first) != 64 {
		t.Fatalf("%q, %v", first, err)
	}
	if again, err := c.core(); again != first || err != nil {
		t.Errorf("the second time: %q, %v", again, err)
	}
	if same, err := other.core(); same != first || err != nil {
		t.Errorf("a copy somewhere else: %q, %v, want %q", same, err, first)
	}

	// Another file at the same path, as an update leaves it.
	next := filepath.Join(dir, "new")
	writeProgram(t, next, "the program, fixed")
	if err := os.Rename(next, here); err != nil {
		t.Fatal(err)
	}
	second, err := c.core()
	if err != nil || second == first {
		t.Errorf("a replaced file: %q, %v, was %q", second, err, first)
	}
	// And one that was written over in place.
	writeProgram(t, here, "the program, fixed again")
	if third, err := c.core(); err != nil || third == second || third == first {
		t.Errorf("a file that was written over: %q, %v", third, err)
	}

	if err := os.Remove(here); err != nil {
		t.Fatal(err)
	}
	if got, err := c.core(); got != "" || err == nil {
		t.Errorf("without the file: %q, %v", got, err)
	}
}

func TestOtherCore(t *testing.T) {
	here := filepath.Join(t.TempDir(), "tailscaled")
	writeProgram(t, here, "the program")
	c := &Config{Tailscaled: here}
	own, err := c.core()
	if err != nil {
		t.Fatal(err)
	}
	for recorded, want := range map[string]bool{own: false, "": true, strings.Repeat("0", 64): true, own[:12]: true} {
		if other, note := c.otherCore(recorded); other != want || note != "" {
			t.Errorf("%q: %v, %q", recorded, other, note)
		}
	}
	// Our own program cannot be read: nothing is guessed, in no direction.
	missing := &Config{Tailscaled: here + " that is not there"}
	for _, recorded := range []string{own, ""} {
		other, note := missing.otherCore(recorded)
		if other || !strings.Contains(note, "not known") || !strings.Contains(note, "fixes") {
			t.Errorf("without our program, %q: %v, %q", recorded, other, note)
		}
	}
}

// The record is only of a program that was certainly the one that started.
func TestStartedCore(t *testing.T) {
	dir := t.TempDir()
	here := filepath.Join(dir, "tailscaled")
	writeProgram(t, here, "the program")
	c := &Config{Tailscaled: here}
	before, err := c.core()
	if core, note := c.startedCore(before, err); core != before || note != "" || err != nil {
		t.Errorf("nothing changed: %q, %q, %v", core, note, err)
	}

	before, err = c.core()
	next := filepath.Join(dir, "new")
	writeProgram(t, next, "the program, fixed")
	if err := os.Rename(next, here); err != nil {
		t.Fatal(err)
	}
	if core, note := c.startedCore(before, err); core != "" || !strings.Contains(note, "replaced") {
		t.Errorf("replaced during the start: %q, %q", core, note)
	}
	// The same content again is the same program, whichever file it was.
	before, err = c.core()
	writeProgram(t, next, "the program, fixed")
	if err := os.Rename(next, here); err != nil {
		t.Fatal(err)
	}
	if core, note := c.startedCore(before, err); core != before || note != "" {
		t.Errorf("replaced by the same: %q, %q", core, note)
	}

	// It could not be read before the start, but it started.
	_, err = (&Config{Tailscaled: here + " that is not there"}).core()
	if core, note := c.startedCore("", err); core != "" || !strings.Contains(note, "not known") {
		t.Errorf("not readable: %q, %q", core, note)
	}
}

// A record of an older layer has no program, and one of a newer layer may
// have fields that this one does not know.
func TestCoreInTheRecord(t *testing.T) {
	var old process
	if err := json.Unmarshal([]byte(`{"pid": 7, "started": "x", "port_443": true}`), &old); err != nil || old.Core != "" || old.PID != 7 {
		t.Errorf("%+v, %v", old, err)
	}
	b, err := json.Marshal(process{Core: "abc", Port443: true})
	if err != nil || !strings.Contains(string(b), `"port_443":true,"core":"abc"`) {
		t.Errorf("%s, %v", b, err)
	}
	if b, _ := json.Marshal(process{}); strings.Contains(string(b), "core") {
		t.Errorf("without a program: %s", b)
	}
	if short("0123456789abcdef") != "0123456789ab" || short("") != "" {
		t.Error("short")
	}
}
