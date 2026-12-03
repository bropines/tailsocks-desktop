package update

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

func fakeSystem(sys SystemProxy, err error) func(context.Context) (SystemProxy, error) {
	return func(context.Context) (SystemProxy, error) { return sys, err }
}

func TestRouteDecision(t *testing.T) {
	macProxy := SystemProxy{Enabled: true, HTTPS: "sys.lan:3128"}
	accounts := func(id string) (string, error) {
		switch id {
		case "ok":
			return "http://127.0.0.1:8080", nil
		case "off":
			return "", errors.New("the account is turned off")
		}
		return "", errors.New("no such account")
	}
	for _, c := range []struct {
		name   string
		route  *protocol.UpdateRoute
		env    []string
		sys    SystemProxy
		sysErr error
		proxy  string
		source string
		fail   string // a part of the reason; "" for none
	}{
		{name: "nothing", source: "direct"},
		{name: "auto, variable", env: []string{"HTTPS_PROXY=http://me:secret@v.lan:1"}, sys: macProxy, proxy: "http://v.lan:1", source: "env"},
		{name: "auto, variable stays away from GitHub", env: []string{"HTTPS_PROXY=http://v.lan:1", "NO_PROXY=github.com"}, sys: macProxy, source: "direct"},
		{name: "auto, system", sys: macProxy, proxy: "http://sys.lan:3128", source: "system"},
		{name: "auto, system socks", sys: SystemProxy{Enabled: true, SOCKS: "s.lan:1080"}, proxy: "socks5://s.lan:1080", source: "system"},
		{name: "auto, system cannot be read", sysErr: errors.New("x"), source: "direct"},
		{name: "auto, system script is not an error", sys: SystemProxy{Auto: true}, source: "direct"},
		{name: "auto, bad variable refuses", env: []string{"HTTPS_PROXY=ftp://v.lan"}, sys: macProxy, fail: "the proxy in the variable"},
		{name: "auto by name", route: &protocol.UpdateRoute{Mode: "auto"}, sys: macProxy, proxy: "http://sys.lan:3128", source: "system"},
		{name: "system", route: &protocol.UpdateRoute{Mode: "system"}, env: []string{"HTTPS_PROXY=http://v.lan:1"}, sys: macProxy, proxy: "http://sys.lan:3128", source: "system"},
		{name: "system, none", route: &protocol.UpdateRoute{Mode: "system"}, source: "system"},
		{name: "system, bypass", route: &protocol.UpdateRoute{Mode: "system"}, sys: SystemProxy{Enabled: true, HTTPS: "p:1", Bypass: []string{"*.local", "<local>", "github.com"}}, source: "system"},
		{name: "system, unreadable", route: &protocol.UpdateRoute{Mode: "system"}, sysErr: errors.New("scutil gave no answer"), fail: "scutil gave no answer"},
		{name: "system, script only", route: &protocol.UpdateRoute{Mode: "system"}, sys: SystemProxy{Auto: true}, fail: "script"},
		{name: "account", route: &protocol.UpdateRoute{Mode: "account", Account: "ok"}, proxy: "http://127.0.0.1:8080", source: "account"},
		{name: "account, refused", route: &protocol.UpdateRoute{Mode: "account", Account: "off"}, fail: "turned off"},
		{name: "account, unknown", route: &protocol.UpdateRoute{Mode: "account", Account: "gone"}, fail: "no such account"},
		{name: "direct beats the variables", route: &protocol.UpdateRoute{Mode: "direct"}, env: []string{"HTTPS_PROXY=http://v.lan:1"}, sys: macProxy, source: "direct"},
		{name: "custom http", route: &protocol.UpdateRoute{Mode: "custom", Address: "http://c.lan:8080"}, proxy: "http://c.lan:8080", source: "custom"},
		{name: "custom without a scheme", route: &protocol.UpdateRoute{Mode: "custom", Address: " c.lan:8080 "}, proxy: "http://c.lan:8080", source: "custom"},
		{name: "custom socks5h", route: &protocol.UpdateRoute{Mode: "custom", Address: "socks5h://me:secret@c.lan:1080"}, proxy: "socks5h://c.lan:1080", source: "custom"},
		{name: "custom https", route: &protocol.UpdateRoute{Mode: "custom", Address: "https://c.lan"}, proxy: "https://c.lan", source: "custom"},
		{name: "custom empty", route: &protocol.UpdateRoute{Mode: "custom"}, fail: "empty"},
		{name: "custom scheme", route: &protocol.UpdateRoute{Mode: "custom", Address: "socks4://me:secret@c.lan:1"}, fail: "must start with"},
		{name: "custom no host", route: &protocol.UpdateRoute{Mode: "custom", Address: "http://:8080"}, fail: "no host"},
		{name: "custom port", route: &protocol.UpdateRoute{Mode: "custom", Address: "http://me:secret@c.lan:99999"}, fail: "port"},
		{name: "custom path", route: &protocol.UpdateRoute{Mode: "custom", Address: "http://c.lan:1/x"}, fail: "only a scheme"},
		{name: "custom garbage", route: &protocol.UpdateRoute{Mode: "custom", Address: "http://me:secret%zz@c.lan"}, fail: "not an address"},
		{name: "unknown way", route: &protocol.UpdateRoute{Mode: "teleport"}, fail: "not known"},
	} {
		checker := &Checker{Environ: append([]string{"X=y"}, c.env...), System: fakeSystem(c.sys, c.sysErr), Account: accounts}
		got := checker.Proxy(t.Context(), c.route)
		if (got.Error == "") != (c.fail == "") || !strings.Contains(got.Error, c.fail) || strings.Contains(got.Error, "secret") {
			t.Errorf("%s: error %q, want one with %q", c.name, got.Error, c.fail)
		}
		if got.Proxy != c.proxy || got.Source != c.source {
			t.Errorf("%s: %+v, want %q from %q", c.name, got, c.proxy, c.source)
		}
		if c.fail != "" && (got.Proxy != "" || got.Source != "") {
			t.Errorf("%s: a refusal must name no proxy: %+v", c.name, got)
		}
	}
}

// A route that is refused asks nobody, it is never a direct question.
func TestRefusedRouteAsksNobody(t *testing.T) {
	g := newGitHub(t)
	g.answer = func(w http.ResponseWriter, r *http.Request) {}
	checker := g.checker()
	checker.System = fakeSystem(SystemProxy{}, nil)
	route := &protocol.UpdateRoute{Mode: "custom", Address: "http://c.lan:99999"}
	got := checker.Check(t.Context(), protocol.UpdateParams{Version: "0.1.0", Route: route})
	if got.Result != protocol.UpdateFailed || !strings.Contains(got.Error, "port") || len(g.dialed) != 0 || got.Source != "" {
		t.Errorf("%+v, connected to %q", got, g.dialed)
	}
}

func TestParseSystem(t *testing.T) {
	mac := parseScutil(`<dictionary> {
  ExceptionsList : <array> {
    0 : *.local
    1 : 169.254/16
  }
  HTTPEnable : 1
  HTTPPort : 8080
  HTTPProxy : plain.lan
  HTTPSEnable : 1
  HTTPSPort : 3128
  HTTPSProxy : sys.lan
  SOCKSEnable : 0
}`)
	if !mac.Enabled || mac.HTTPS != "sys.lan:3128" || mac.SOCKS != "" || len(mac.Bypass) != 2 || mac.Bypass[0] != "*.local" {
		t.Errorf("scutil: %+v", mac)
	}
	if off := parseScutil("<dictionary> {\n  HTTPSEnable : 0\n  HTTPSProxy : sys.lan\n  ProxyAutoConfigEnable : 1\n}"); off.Enabled || !off.Auto {
		t.Errorf("scutil off: %+v", off)
	}
	win := parseReg("\r\nHKEY_CURRENT_USER\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings\r\n    ProxyEnable    REG_DWORD    0x1\r\n    ProxyServer    REG_SZ    http=a:1;https=b.lan:2;socks=c:3\r\n    ProxyOverride    REG_SZ    *.local;<local>\r\n")
	if !win.Enabled || win.HTTPS != "b.lan:2" || win.SOCKS != "c:3" || win.All != "" || len(win.Bypass) != 2 {
		t.Errorf("reg: %+v", win)
	}
	if all := parseReg("    ProxyEnable    REG_DWORD    0x1\r\n    ProxyServer    REG_SZ    p.lan:8080\r\n"); all.All != "p.lan:8080" || !all.Enabled {
		t.Errorf("reg all: %+v", all)
	}
	if off := parseReg("    ProxyEnable    REG_DWORD    0x0\r\n    ProxyServer    REG_SZ    p.lan:8080\r\n    AutoConfigURL    REG_SZ    http://x/pac\r\n"); off.Enabled || !off.Auto {
		t.Errorf("reg off: %+v", off)
	}
	gnome := parseGSettings(`org.gnome.system.proxy autoconfig-url ''
org.gnome.system.proxy ignore-hosts ['localhost', '127.0.0.0/8']
org.gnome.system.proxy mode 'manual'
org.gnome.system.proxy.http host 'plain.lan'
org.gnome.system.proxy.http port 8080
org.gnome.system.proxy.https host 'g.lan'
org.gnome.system.proxy.https port 3128
org.gnome.system.proxy.socks host ''
org.gnome.system.proxy.socks port 0
`)
	if !gnome.Enabled || gnome.HTTPS != "g.lan:3128" || gnome.SOCKS != "" || len(gnome.Bypass) != 2 || gnome.Bypass[0] != "localhost" {
		t.Errorf("gsettings: %+v", gnome)
	}
	if none := parseGSettings("org.gnome.system.proxy mode 'none'\n"); none.Enabled || none.Auto {
		t.Errorf("gsettings none: %+v", none)
	}
}
