package account

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The addresses are those of Android's TestValidateProxyURL, and more.
func TestParseControlProxy(t *testing.T) {
	for _, tt := range []struct{ in, address, password string }{
		{"", "", ""},
		{" none ", "none", ""},
		{"socks5://127.0.0.1:1080", "socks5://127.0.0.1:1080", ""},
		{"socks5h://proxy.lan:1080", "socks5h://proxy.lan:1080", ""},
		{"http://user:pass@10.0.0.1:3128", "http://user@10.0.0.1:3128", "pass"},
		{" HTTPS://Proxy.Example:443/ ", "https://proxy.example:443", ""},
		{"socks5://[::1]:01080", "socks5://[::1]:1080", ""},
		{"http://only-name@proxy:80", "http://only-name@proxy:80", ""},
		{"http://u%40x:p%23%2F%3F%25%40s@proxy:80", "http://u%40x@proxy:80", "p#/?%@s"},
	} {
		address, password, err := ParseControlProxy(tt.in)
		if err != nil || address != tt.address || password != tt.password {
			t.Errorf("%q: %q, %q, %v", tt.in, address, password, err)
		}
		if again, _, err := ParseControlProxy(address); err != nil || again != address {
			t.Errorf("%q is not a stable form: %q, %v", address, again, err)
		}
	}
	long := strings.Repeat("x", 256)
	for _, bad := range []string{
		"127.0.0.1:1080", "proxy", "ftp://proxy:21", "socks4://proxy:1080", "socks5://:1080",
		"http://proxy.lan", "http://proxy.lan:0", "http://proxy.lan:65536",
		"http://u:secret#ss@proxy.lan:80", "http://u:secret?ss@proxy.lan:80", "http://u:secret/ss@proxy.lan:80",
		"http://u:secret%zz@proxy.lan:80", "http://proxy.lan:80/path", "socks5://proxy.lan:1080?x=y", "http://[::1",
		"http://:secret@proxy:80", "http://a%3Ab:secret@proxy:80", "socks5://u:secret%0A@proxy:80",
		"socks5://" + long + ":secret@proxy:80", "socks5://u:" + long + "@proxy:80",
	} {
		_, _, err := ParseControlProxy(bad)
		if err == nil {
			t.Errorf("%q was accepted", bad)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("the error repeats the password: %v", err)
		}
	}
	if CheckControlProxyPassword("none", "x") == nil || CheckControlProxyPassword("", "x") == nil {
		t.Error("a password without a proxy was accepted")
	}
}

func TestParseDNSServers(t *testing.T) {
	for in, want := range map[string]string{
		"":                                 "",
		" , ;":                             "",
		"9.9.9.9":                          "9.9.9.9",
		" 192.168.1.1 ;1.1.1.1\n1.1.1.1 ":  "192.168.1.1,1.1.1.1",
		"2620:00FE::fe,::ffff:9.9.9.9":     "2620:fe::fe,9.9.9.9",
		"fd00::1, 100.64.0.5, 127.0.0.1":   "fd00::1,100.64.0.5,127.0.0.1",
		"1.1.1.1,8.8.8.8":                  "1.1.1.1,8.8.8.8",
		"8.8.8.8,1.1.1.1":                  "8.8.8.8,1.1.1.1", // the order matters
		"8.8.8.8,2001:4860:4860:0:0:0:0:8": "8.8.8.8,2001:4860:4860::8",
	} {
		got, err := ParseDNSServers(in)
		if err != nil || got != want {
			t.Errorf("%q: %q, %v, want %q", in, got, err, want)
		}
		if again, err := ParseDNSServers(got); err != nil || again != got {
			t.Errorf("%q is not a stable form: %q, %v", got, again, err)
		}
	}
	for _, bad := range []string{"dns.example", "1.1.1.1:53", "1.1.1", "https://dns/dns-query", "0.0.0.0", "224.0.0.1",
		"100.100.100.100", "fd7a:115c:a1e0::53", "1.1.1.1,nothing"} {
		if got, err := ParseDNSServers(bad); err == nil {
			t.Errorf("%q was accepted as %q", bad, got)
		}
	}
}

func TestSecrets(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "account")
	want := func(value string) {
		t.Helper()
		if got, err := ReadSecret(dir, "name"); err != nil || got != value {
			t.Errorf("%q, %v, want %q", got, err, value)
		}
	}
	write := func(value string) {
		t.Helper()
		if err := WriteSecret(dir, "name", value); err != nil {
			t.Fatal(err)
		}
		want(value)
	}
	want("") // not even the folder is there
	write("")
	write("one")
	write(" two\n")
	if fi, err := os.Stat(filepath.Join(dir, "name")); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("%v, %v", fi.Mode(), err)
	}
	write("")
	write("")
	if err := os.Mkdir(filepath.Join(dir, "name"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSecret(dir, "name"); err == nil {
		t.Error("a secret that cannot be read is no error")
	}
}
