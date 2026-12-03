package supervisor

import (
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
)

// An older layer has recorded no boot ID. Its daemon is found and can be
// stopped. Another process with the same number and start time, which can be
// there after a restart of the computer, is left alone.
func TestOldRecord(t *testing.T) {
	for _, mine := range []bool{true, false} {
		p := newPortsTest(t, account.Settings{})
		dir := p.i.cfg.Dir(p.other.ID)
		if mine {
			dir = p.i.cfg.Dir(p.i.acc.ID)
		}
		c := exec.Command(os.Args[0], "-test.run=^TestPortsChild$", "--", stateDirArg+dir+"/state")
		c.Env = append(os.Environ(), "SUPERVISOR_TEST_CHILD=1")
		proc.Detach(c)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan struct{})
		go func() {
			c.Wait()
			close(ended)
		}()
		t.Cleanup(func() {
			c.Process.Kill()
			<-ended
		})
		id, err := proc.Identify(c.Process.Pid)
		if err == nil {
			err = account.WriteFile(p.i.pidFile(), []byte(`{"pid":`+strconv.Itoa(id.PID)+`,"started":"`+id.Started+`"}`))
		}
		if err != nil {
			t.Fatal(err)
		}

		found, err := p.i.Daemon()
		if want := map[bool]proc.ID{true: id, false: {}}[mine]; found != want || err != nil {
			t.Errorf("ours %v: found %+v, %v, want %+v", mine, found, err, want)
		}
		if err := p.i.Stop(func() error { return nil }); err != nil {
			t.Errorf("ours %v: the stop: %v", mine, err)
		}
		if p.runs(id) == mine {
			t.Errorf("ours %v: after the stop it runs: %v", mine, mine)
		}
	}
}
