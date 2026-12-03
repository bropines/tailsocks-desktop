package account

import "testing"

func TestParseNetworks(t *testing.T) {
	for in, want := range map[string]string{
		"": "", " \n": "",
		"10.0.0.0/8": "10.0.0.0/8",
		" 10.0.0.0/8; 192.0.2.7\n2001:DB8::/32,,10.0.0.0/8 ": "10.0.0.0/8,192.0.2.7/32,2001:db8::/32",
	} {
		if got, err := ParseNetworks(in); err != nil || got != want {
			t.Errorf("%q: %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"10.0.0.0/8, x", "10.0.0.1/8", "0.0.0.0/0", "0.0.0.0/1 128.0.0.0/1", "::/0", "example.com"} {
		if got, err := ParseNetworks(in); err == nil || got != "" {
			t.Errorf("%q: %q, want an error", in, got)
		}
	}
}
