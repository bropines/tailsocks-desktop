package pac

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// evaluate parses the emitted conditions, not the configuration that made
// them. Unknown statements or operators fail the test instead of being ignored.
func evaluate(t *testing.T, script, host string) string {
	t.Helper()
	lines := strings.Split(script, "\n")
	if len(lines) < 5 || lines[0] != "function FindProxyForURL(url, host) {" || lines[1] != `  host = host.toLowerCase().replace(/\.$/, "");` || lines[len(lines)-3] != `  return "DIRECT";` || lines[len(lines)-2] != "}" || lines[len(lines)-1] != "" {
		t.Fatalf("unexpected PAC: %s", script)
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	parts := strings.Split(host, ".")
	var eval func(ast.Expr) any
	eval = func(e ast.Expr) any {
		switch x := e.(type) {
		case *ast.ParenExpr:
			return eval(x.X)
		case *ast.Ident:
			if x.Name == "host" {
				return host
			}
		case *ast.SelectorExpr:
			if name, ok := x.X.(*ast.Ident); ok && name.Name == "parts" && x.Sel.Name == "length" {
				return float64(len(parts))
			}
		case *ast.IndexExpr:
			if name, ok := x.X.(*ast.Ident); ok && name.Name == "parts" {
				return parts[int(eval(x.Index).(float64))]
			}
		case *ast.BasicLit:
			if x.Kind == token.INT {
				n, err := strconv.ParseFloat(x.Value, 64)
				if err == nil {
					return n
				}
			}
			if x.Kind == token.STRING {
				s, err := strconv.Unquote(x.Value)
				if err == nil {
					return s
				}
			}
		case *ast.BinaryExpr:
			switch x.Op {
			case token.EQL:
				return eval(x.X) == eval(x.Y)
			case token.LOR:
				return eval(x.X).(bool) || eval(x.Y).(bool)
			case token.LAND:
				return eval(x.X).(bool) && eval(x.Y).(bool)
			case token.LEQ:
				return eval(x.X).(float64) <= eval(x.Y).(float64)
			case token.GEQ:
				return eval(x.X).(float64) >= eval(x.Y).(float64)
			}
		case *ast.CallExpr:
			if name, ok := x.Fun.(*ast.Ident); ok {
				switch name.Name {
				case "Number":
					if len(x.Args) == 1 {
						s := eval(x.Args[0]).(string)
						if s == "" {
							return float64(0)
						}
						n, err := strconv.ParseFloat(s, 64)
						if err != nil {
							return math.NaN()
						}
						return n
					}
				case "String":
					if len(x.Args) == 1 {
						return strconv.FormatFloat(eval(x.Args[0]).(float64), 'f', -1, 64)
					}
				case "isFinite":
					if len(x.Args) == 1 {
						n := eval(x.Args[0]).(float64)
						return !math.IsNaN(n) && !math.IsInf(n, 0)
					}
				case "dnsDomainIs":
					if len(x.Args) == 2 {
						return strings.HasSuffix(eval(x.Args[0]).(string), eval(x.Args[1]).(string))
					}
				case "isInNet":
					if len(x.Args) == 3 && eval(x.Args[1]) == "100.64.0.0" && eval(x.Args[2]) == "255.192.0.0" {
						ip, err := netip.ParseAddr(eval(x.Args[0]).(string))
						if err != nil {
							t.Fatalf("PAC tried to resolve a name: %q", host)
						}
						return netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
					}
				}
			}
		}
		t.Fatalf("unexpected expression %T", e)
		return nil
	}
	line := regexp.MustCompile(`^  if \((.*)\) return ("[^"]*");$`)
	for _, s := range lines[2 : len(lines)-3] {
		if s == `  var parts = host.split(".");` {
			continue
		}
		m := line.FindStringSubmatch(s)
		if m == nil {
			t.Fatalf("unexpected statement %q", s)
		}
		e, err := parser.ParseExpr(m[1])
		if err != nil {
			t.Fatal(err)
		}
		if eval(e).(bool) {
			result, err := strconv.Unquote(m[2])
			if err != nil {
				t.Fatal(err)
			}
			return result
		}
	}
	return "DIRECT"
}

func TestHTTPAndFindProxyForURL(t *testing.T) {
	script, err := Script(Config{Domains: []string{"Example.COM", "bücher.example"}, CGNAT: true, HTTPPort: 24321})
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(Handler(script))
	defer s.Close()
	resp, err := http.Get(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/x-ns-proxy-autoconfig" {
		t.Fatalf("HTTP status %d, type %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	for _, tt := range []struct{ host, want string }{
		{"example.com", "PROXY 127.0.0.1:24321"}, {"WWW.EXAMPLE.COM.", "PROXY 127.0.0.1:24321"},
		{"badexample.com", "DIRECT"}, {"example.com.other", "DIRECT"}, {"xn--bcher-kva.example", "PROXY 127.0.0.1:24321"},
		{"100.64.0.1", "PROXY 127.0.0.1:24321"}, {"100.127.255.255", "PROXY 127.0.0.1:24321"}, {"100.128.0.1", "DIRECT"},
		{"100.500.0.1", "DIRECT"}, {"100.70.1.example", "DIRECT"}, {"100.nan.0.1", "DIRECT"},
	} {
		if got := evaluate(t, string(body), tt.host); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.host, got, tt.want)
		}
	}
}

func TestInvalidDomainsAreRejected(t *testing.T) {
	for _, domain := range []string{"", ".example", "example..com", "-example.com", "example.com\";alert(1)", "*.example.com", "example.com/path"} {
		if _, err := Script(Config{Domains: []string{domain}, HTTPPort: 1234}); err == nil {
			t.Errorf("accepted %q", domain)
		}
	}
	if _, err := Script(Config{HTTPPort: 0}); err == nil {
		t.Fatal("accepted missing proxy port")
	}
	script, err := Script(Config{HTTPPort: 1234})
	if err != nil {
		t.Fatal(err)
	}
	if got := evaluate(t, script, "100.64.0.1"); got != "DIRECT" {
		t.Fatalf("optional CGNAT: %s", got)
	}
}

func TestScriptThroughSOCKS5(t *testing.T) {
	script, err := Script(Config{Domains: []string{"example.com"}, SOCKSPort: 1055})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(script, `"SOCKS5 127.0.0.1:1055; SOCKS 127.0.0.1:1055"`) || strings.Contains(script, "PROXY") || strings.Contains(script, "DIRECT;") {
		t.Errorf("the script must name only SOCKS5, with no fallback:\n%s", script)
	}
	if _, err := Script(Config{}); err == nil {
		t.Error("no port at all must be an error")
	}
}
