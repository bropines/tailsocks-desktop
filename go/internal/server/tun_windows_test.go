package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/tunwin"
)

func TestTUNCommandsWindows(t *testing.T) {
	all := fmt.Sprint(tunCommands("windows", "S-1-5-21-1"))
	for _, command := range []string{"create", "start", "stop"} {
		if want := "sc.exe " + command + " " + tunwin.ServiceName; !strings.Contains(all, want) {
			t.Errorf("%q is not in the commands: %s", want, all)
		}
	}
}
