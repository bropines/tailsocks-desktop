package doctor

import (
	"errors"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func TestByeDPI(t *testing.T) {
	account := func(on bool, program string, bundled bool) []Account {
		o := protocol.Options{ByeDPI: on, ByeDPIProgram: program}
		return []Account{{Account: protocol.Account{Options: o, ByeDPI: &protocol.ByeDPI{Bundled: bundled}}}}
	}
	old := []Account{{Account: protocol.Account{Options: protocol.Options{ByeDPI: true}}}}
	for _, tt := range []struct {
		what     string
		accounts []Account
		code     string // "" for nothing to say
	}{
		{"there", account(true, "", true), "byedpi-ok"},
		{"missing", account(true, "", false), "byedpi-missing"},
		{"missing for the second account", append(account(false, "", false), account(true, "", false)...), "byedpi-missing"},
		{"the user's own", account(true, "/own/ciadpi", false), ""},
		{"off", account(false, "", false), ""},
		{"not known", old, ""},
		{"no accounts", nil, ""},
	} {
		got := byeDPI(tt.accounts)
		if len(got) == 0 && tt.code == "" || len(got) == 1 && got[0].Code == tt.code {
			continue
		}
		t.Errorf("%s: %+v, want %q", tt.what, got, tt.code)
	}
}

func TestDPI(t *testing.T) {
	off := []Account{{Account: protocol.Account{ID: "a1"}}}
	on := append([]Account{{Account: protocol.Account{ID: "a2", Options: protocol.Options{ByeDPI: true}}}}, off...)
	failed := errors.New("the reason")
	zapret := []process{{1, "init"}, {7, "nfqws"}}
	for _, tt := range []struct {
		what     string
		accounts []Account
		list     []process
		err      error
		code     string // "" for nothing to say
		names    string
	}{
		{"both", on, zapret, nil, "dpi-both", "nfqws (PID 7)"},
		{"on Windows", on, []process{{8, "GoodbyeDPI.exe"}, {9, "winws2.exe"}}, nil, "dpi-both", "GoodbyeDPI.exe (PID 8), winws2.exe (PID 9)"},
		{"found in an incomplete list", on, zapret, failed, "dpi-both", "nfqws (PID 7)"},
		{"only the other one", off, zapret, nil, "dpi-other", "nfqws (PID 7)"},
		{"only ours", on, []process{{5, "ciadpi"}, {6, "nfqws-helper"}}, nil, "", ""},
		{"not known", on, nil, failed, "dpi-unknown", ""},
		{"not known and not needed", off, nil, failed, "", ""},
		{"no accounts", nil, nil, nil, "", ""},
	} {
		got := dpi(tt.accounts, tt.list, tt.err)
		switch {
		case tt.code == "" && len(got) == 0:
		case len(got) != 1 || got[0].Code != tt.code || got[0].Args["what"] != tt.names:
			t.Errorf("%s: %+v", tt.what, got)
		case strings.ContainsAny(got[0].Text, "{}"):
			t.Errorf("%s: %s", tt.what, got[0].Text)
		}
	}
}
