package account

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tailscale.com/util/dnsname"
)

func TestNewNodeName(t *testing.T) {
	long := strings.Repeat("a", 52) + "-" + strings.Repeat("b", 30)
	named := func(names ...string) (list []Account) {
		for _, name := range names {
			list = append(list, Account{NodeName: name})
		}
		return list
	}
	for _, tt := range []struct {
		host string
		list []Account
		want string
	}{
		{"pc", nil, "pc-tailsocks"},
		{"Alices-MacBook.local", nil, "alices-macbook-tailsocks"},
		{"My_PC.example.com", nil, "my-pc-tailsocks"},
		{"pc", named(""), "pc-tailsocks"}, // one from before this setting
		{"pc", named("pc-tailsocks"), "pc-tailsocks-2"},
		{"pc", named("pc-tailsocks", "pc-tailsocks-2"), "pc-tailsocks-3"},
		{"pc", named("pc-tailsocks-2"), "pc-tailsocks"},
		{"", nil, "tailsocks"},
		{"компьютер", named("tailsocks"), "tailsocks-2"},
		{long, nil, strings.Repeat("a", 52) + "-tailsocks"}, // never two hyphens
		{long, named(strings.Repeat("a", 52) + "-tailsocks"), strings.Repeat("a", 51) + "-tailsocks-2"},
	} {
		got := newNodeName(tt.host, tt.list)
		if got != tt.want {
			t.Errorf("%q with %d accounts: %q, want %q", tt.host, len(tt.list), got, tt.want)
		}
		if err := dnsname.ValidLabel(got); err != nil {
			t.Errorf("%q: %v", tt.host, err)
		}
	}
}

// An account from before this setting never gets a name, so a login does not
// rename its device. The name of a new one stays.
func TestOnlyNewAccountsGetANodeName(t *testing.T) {
	root := t.TempDir()
	old := `{"version":1,"accounts":[{"id":"0123456789ab","name":"old","socks_port":1,"http_port":2,"enabled":false}]}`
	if err := os.WriteFile(filepath.Join(root, "accounts.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for range 2 {
		a, err := s.Add("new", "", notBusy)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, a.NodeName)
	}
	// Not always the first with "-2": a long name of the computer is cut more
	// for the second, see TestNewNodeName.
	if !strings.HasSuffix(names[0], "tailsocks") || !strings.HasSuffix(names[1], "tailsocks-2") {
		t.Errorf("the new names are %q", names)
	}
	for _, name := range names {
		if err := dnsname.ValidLabel(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	if s, err = Open(root); err != nil {
		t.Fatal(err)
	}
	if l := s.List(); len(l) != 3 || l[0].NodeName != "" || l[1].NodeName != names[0] || l[2].NodeName != names[1] {
		t.Errorf("read back %+v", l)
	}
}
