package supervisor

import (
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
)

// A wrong yes could end another process, and a wrong no could start a second
// daemon. So neither depends on how the data folder is written.
func TestIsDaemon(t *testing.T) {
	const id, other = "0123456789ab", "ba9876543210"
	i := &Instance{cfg: &Config{Root: "root"}, acc: account.Account{ID: id}}
	for _, tt := range []struct {
		name string
		args []string
		want bool
	}{
		{"its daemon", []string{"tailscaled", "--port=0", "--statedir=/data/accounts/" + id + "/state", "--socket=/x"}, true},
		{"its daemon on Windows", []string{"tailscaled", `--statedir=C:\data\accounts\` + id + `\state`}, true},
		{"another account's", []string{"tailscaled", "--statedir=/data/accounts/" + other + "/state"}, false},
		{"another program in its folder", []string{"tail", "-f", "/data/accounts/" + id + "/logs/tailscaled.log"}, false},
		{"another program", []string{"bash"}, false},
		{"nothing", nil, false},
	} {
		if got := i.isDaemon(tt.args); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}
