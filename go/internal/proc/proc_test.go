package proc

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("PROC_TEST_CHILD") != "" {
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func startChild(t *testing.T) (*exec.Cmd, ID) {
	t.Helper()
	c := exec.Command(os.Args[0])
	c.Env = append(os.Environ(), "PROC_TEST_CHILD=1")
	Detach(c)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill() })
	id, err := Identify(c.Process.Pid)
	if err != nil || id.Started == "" {
		t.Fatalf("Identify: %+v, %v", id, err)
	}
	return c, id
}

func TestStop(t *testing.T) {
	c, id := startChild(t)
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	if alive, err := id.Alive(); !alive || err != nil {
		t.Fatalf("Alive: %v, %v", alive, err)
	}
	if err := id.Stop(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	<-done
	if alive, err := id.Alive(); alive || err != nil {
		t.Fatalf("after Stop: alive %v, %v", alive, err)
	}
	if _, err := Identify(id.PID); !errors.Is(err, ErrGone) {
		t.Errorf("Identify of an ended process: %v", err)
	}
}

// setBoot makes the system as Linux, in this run of the computer.
func setBoot(t *testing.T, boot string, err error) {
	t.Helper()
	old := system
	t.Cleanup(func() { system = old })
	system.boot = func() (string, error) { return boot, err }
}

// After a restart of the computer another process can have the same number
// and start time. It must be left alone, also if that is not known.
func TestStopAfterABoot(t *testing.T) {
	setBoot(t, "boot 1", nil)
	c, id := startChild(t)
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	if id.Boot != "boot 1" {
		t.Fatalf("Identify: %+v", id)
	}
	unknown := errors.New("made-up reason")
	old := id
	old.Boot = ""
	for _, tt := range []struct {
		name    string
		id      ID
		boot    string
		bootErr error
		want    error
	}{
		{"after a boot", id, "boot 2", nil, nil},
		{"an old record", old, "boot 1", nil, errNoBoot},
		{"the boot is not known", id, "", unknown, unknown},
		{"neither is known", old, "", unknown, unknown},
	} {
		setBoot(t, tt.boot, tt.bootErr)
		if alive, err := tt.id.Alive(); alive || !errors.Is(err, tt.want) {
			t.Errorf("%s: alive %v, %v, want %v", tt.name, alive, err, tt.want)
		}
		if err := tt.id.Stop(time.Second); !errors.Is(err, tt.want) {
			t.Errorf("%s: Stop: %v, want %v", tt.name, err, tt.want)
		}
		select {
		case <-done:
			t.Fatalf("%s: the process was ended", tt.name)
		case <-time.After(300 * time.Millisecond):
		}
	}

	setBoot(t, "", unknown)
	if _, err := Identify(id.PID); !errors.Is(err, unknown) {
		t.Errorf("Identify without the boot ID: %v", err)
	}
	// It is still certain that these have ended.
	for _, id := range []ID{{id.PID, "another time", "boot 1"}, {id.PID, "another time", ""}} {
		if alive, err := id.Alive(); alive || err != nil {
			t.Errorf("%+v: alive %v, %v", id, alive, err)
		}
	}

	// CONTROL: in the same run of the computer Stop ends it.
	setBoot(t, "boot 1", nil)
	if err := id.Stop(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("CONTROL: the process still runs")
	}
}

// Where start times are dates, records without a boot ID go on as before, and
// one that somebody else filled in does not matter.
func TestAliveWithoutBoots(t *testing.T) {
	setBoot(t, "", nil)
	_, id := startChild(t)
	if id.Boot != "" {
		t.Errorf("Identify: %+v", id)
	}
	other := id
	other.Boot = "from the TUN service"
	for _, id := range []ID{id, other} {
		if alive, err := id.Alive(); !alive || err != nil {
			t.Errorf("%+v: alive %v, %v", id, alive, err)
		}
	}
}

// An older layer wrote {7, "100"} without a boot ID.
func TestAliveAs(t *testing.T) {
	const mine = "--statedir=mine"
	unreadable := errors.New("made-up reason")
	old, recorded := ID{7, "100", ""}, ID{7, "100", "boot 1"}
	for _, tt := range []struct {
		name          string
		id            ID
		before, after string // the start times of process 7, "" is none
		args          []string
		argsErr       error
		want          ID
		alive         bool
		wantErr       error
	}{
		{"the same boot", old, "100", "100", []string{"tailscaled", mine}, nil, recorded, true, nil},
		{"another process after a boot", old, "100", "100", []string{"bash"}, nil, old, false, nil},
		{"it ended", old, "", "", nil, unreadable, old, false, nil},
		{"its number is used again", old, "200", "200", []string{"tailscaled", mine}, nil, old, false, nil},
		{"it ends meanwhile", old, "100", "", nil, unreadable, old, false, nil},
		{"its number is used again meanwhile", old, "100", "200", []string{"tailscaled", mine}, nil, old, false, nil},
		{"no arguments", old, "100", "100", nil, unreadable, old, false, unreadable},
		// Its arguments do not matter.
		{"a new record", recorded, "100", "100", nil, unreadable, recorded, true, nil},
		{"a new record after a boot", ID{7, "100", "boot 0"}, "100", "100", []string{mine}, nil, ID{7, "100", "boot 0"}, false, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			setBoot(t, "boot 1", nil)
			now := tt.before
			system.startTime = func(pid int) (string, error) {
				if pid != 7 || now == "" {
					return "", ErrGone
				}
				return now, nil
			}
			system.arguments = func(int) ([]string, error) {
				now = tt.after
				return tt.args, tt.argsErr
			}
			id, alive, err := tt.id.AliveAs(func(args []string) bool { return slices.Contains(args, mine) })
			if id != tt.want || alive != tt.alive || !errors.Is(err, tt.wantErr) {
				t.Errorf("got %+v, %v, %v, want %+v, %v, %v", id, alive, err, tt.want, tt.alive, tt.wantErr)
			}
		})
	}
}

// An older layer ignores the new field, and finds the process by the others.
func TestRecord(t *testing.T) {
	b, err := json.Marshal(ID{7, "100", "boot 1"})
	if err != nil || string(b) != `{"pid":7,"started":"100","boot":"boot 1"}` {
		t.Errorf("a new record: %s, %v", b, err)
	}
	var id ID
	if err := json.Unmarshal([]byte(`{"pid":7,"started":"100"}`), &id); err != nil || id != (ID{7, "100", ""}) {
		t.Errorf("an old record: %+v, %v", id, err)
	}
}

func TestProcFS(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if id, err := readBootID(path); id != "" || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no boot ID: %q, %v", id, err)
	}
	if args, err := readArguments(path); args != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no arguments: %q, %v", args, err)
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, empty := range []string{"", "\n"} {
		write(empty)
		if id, err := readBootID(path); id != "" || err == nil {
			t.Errorf("the boot ID %q: %q, %v", empty, id, err)
		}
	}
	write("")
	if args, err := readArguments(path); err == nil {
		t.Errorf("empty arguments: %q", args)
	}
	write("0f5c1c9e-aaaa\n")
	if id, err := readBootID(path); id != "0f5c1c9e-aaaa" || err != nil {
		t.Errorf("the boot ID: %q, %v", id, err)
	}
	write("tailscaled\x00--statedir=/a b\x00\x00")
	if args, err := readArguments(path); !slices.Equal(args, []string{"tailscaled", "--statedir=/a b", ""}) || err != nil {
		t.Errorf("the arguments: %q, %v", args, err)
	}
}

// A PID that now belongs to another process must never be killed.
func TestStopLeavesAnotherProcessAlone(t *testing.T) {
	c, id := startChild(t)
	go c.Wait()
	old := ID{PID: id.PID, Started: "another time"}
	if alive, err := old.Alive(); alive || err != nil {
		t.Fatalf("Alive: %v, %v", alive, err)
	}
	if err := old.Stop(time.Second); err != nil {
		t.Fatal(err)
	}
	if alive, err := id.Alive(); !alive || err != nil {
		t.Fatalf("the other process: alive %v, %v", alive, err)
	}
}
