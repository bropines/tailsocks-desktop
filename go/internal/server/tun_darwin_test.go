package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/tunmac"
)

func TestTUNCommandsDarwin(t *testing.T) {
	all := fmt.Sprintf("%q", tunCommands("darwin", "501"))
	for _, want := range []string{tunmac.ProgramDir, tunmac.Dir, tunmac.Label, tunmac.LastWay} {
		if !strings.Contains(all, strings.Trim(fmt.Sprintf("%q", want), `"`)) {
			t.Errorf("%q is not in the commands: %s", want, all)
		}
	}
}
