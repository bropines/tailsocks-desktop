package server

import (
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/cat"
)

// The tests of the app read exactly these lines back, see the module command
// of its page for TailCat.
func TestTailcatCommand(t *testing.T) {
	for _, tt := range []struct {
		t    account.Tailcat
		want string
	}{
		{
			account.Tailcat{Kind: cat.Client, Forwards: "8080, 18080:80, 3001:192.168.1.5:3001, 5555:[fd7a::1]:5555", Socks: 1080},
			"tailcat forward tcX 8080 18080:80 3001:192.168.1.5:3001 5555:[fd7a::1]:5555\n" +
				"tailcat socks --listen=127.0.0.1:1080 tcX",
		},
		{account.Tailcat{Kind: cat.Client, Socks: 1080}, "tailcat socks --listen=127.0.0.1:1080 tcX"},
		{account.Tailcat{Kind: cat.Client, Forwards: "8080"}, "tailcat forward tcX 8080"},
		{account.Tailcat{Kind: cat.Server, Ports: "22, 8080", Access: cat.Listed}, "tailcat forward tcX 22 8080"},
	} {
		if got := tailcatCommand(tt.t, "tcX"); got != tt.want {
			t.Errorf("%q, want %q", got, tt.want)
		}
	}
}
