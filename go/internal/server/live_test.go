package server

import (
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Everything in these accounts that may say something about a person has the
// word "secret" or a made-up address. None of it may get into this part of the
// report, even without the redaction.
func TestReportFactsHaveNothingPrivate(t *testing.T) {
	node := protocol.Node{ID: "secret-id", Name: "secret.example.ts.net", IPs: []string{"100.64.0.77"}, Owner: "secret@example.com"}
	a := protocol.Account{
		ID: "secret-id", Name: "My secret name", ControlURL: "https://secret.example",
		SocksAddr: "127.0.0.1:10777", HTTPAddr: "127.0.0.1:10778",
		Process: protocol.ProcessRunning, State: "Running", Problem: "a secret reason",
		LoginURL: "https://secret.example/a/1", User: "secret@example.com",
		Self: &node, ExitNode: "secret-id", Peers: []protocol.Node{node},
		Prefs: &protocol.Prefs{Hostname: "secret-pc", ExitNodeLAN: true},
		Options: protocol.Options{
			ControlProxy: "socks5://secret@198.51.100.77:1080", ControlProxyPassword: true,
			DNSServers: "198.51.100.77,9.9.9.9", KillSwitchAllow: "198.51.100.0/24", ProxyAuth: true,
		},
		Settings:            &protocol.Settings{RestartLimit: 7, OpenSocks: true, Strict: true, OpenPorts: "10777,udp:10778"},
		Reach:               &protocol.Reach{State: protocol.ReachMayBeOpen, Reason: "a secret reason"},
		ReachStopped:        &protocol.ReachStopped{Reason: "a secret reason", NotSaved: "a secret reason"},
		ControlProxyIgnored: []string{"socks5://198.51.100.77:1"},
		ControlProblem:      &protocol.ControlProblem{Reason: "a secret reason"},
		Taildrop:            &protocol.Taildrop{Folder: "/home/secret"},
	}
	byedpi := a
	byedpi.Options.ByeDPI, byedpi.Options.ByeDPIFlags = true, "--secret"
	byedpi.Options.ByeDPIProgram = "/home/secret/ciadpi"
	byedpi.ByeDPI = &protocol.ByeDPI{
		State: protocol.ByeDPIRunning, Problem: "a secret reason", Addr: "127.0.0.1:10777", Ignored: []string{"--secret"},
	}
	f := facts{
		protocol.Live{
			At: 1800000000, Wanted: true, Started: 1800000000 - 8040, Problem: "a secret reason",
			Network: &protocol.LiveNetwork{Relay: "secret", Direct: 2, Relayed: 3, PeerRelay: 4, Unknown: 5, Rx: 6 << 20, Tx: 7 << 20},
		},
		protocol.Exposure{
			Serve: &protocol.Serve{Host: "secret.example.ts.net", Entries: []protocol.ServeEntry{
				{Address: "https://secret.example", Target: "http://198.51.100.77", Path: "/secret", Internet: true},
				{Address: "secret"},
			}},
			ServeProblem: "a secret reason", NodeProblem: "a secret reason",
			Node: &protocol.ExposedNode{Routes: []string{"198.51.100.0/24"}, SSH: true, More: []string{protocol.ExposedWebClient}},
		},
	}
	text := strings.Join(reportFacts(a, f), "\n")
	for _, part := range []string{
		"Wanted: yes, tailscaled runs for: 2h14m",
		"Home relay: yes, devices with traffic: 2 direct, 3 through a relay, 4 through another device, 5 in an unknown way",
		"Received: 6 MB, sent: 7 MB", "a proxy (socks5)", "cannot be reached", "Own DNS servers: 2,",
		"local network if the exit node fails: yes", "Proxy password: yes", "Restarts in a row: 7",
		"SOCKS5 yes, HTTP no", "closed to the tailnet: yes, except: 2", "not in force: may_be_open", "It was stopped",
		"Offers: exit node no, subnets 1, SSH yes, more: web_client", "Serve: 2, with Funnel: 1",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("%q is missing:\n%s", part, text)
		}
	}
	text += "\n" + strings.Join(reportFacts(byedpi, f), "\n")
	if !strings.Contains(text, "ByeDPI (running, own arguments: yes, own program: yes)") {
		t.Errorf("ByeDPI is missing:\n%s", text)
	}
	for _, private := range []string{"secret", "198.51", "100.64", "127.0.0.1", "1077", "9.9.9.9", "example", "/home"} {
		if strings.Contains(text, private) {
			t.Errorf("it has %q:\n%s", private, text)
		}
	}
}

// What nobody has said is not "no".
func TestReportFactsSayWhatIsNotKnown(t *testing.T) {
	text := strings.Join(reportFacts(protocol.Account{}, facts{}), "\n")
	for _, part := range []string{"Wanted: not known", "Devices with traffic: not known", "Offers: not known", "Serve: not known"} {
		if !strings.Contains(text, part) {
			t.Errorf("%q is missing:\n%s", part, text)
		}
	}
	for _, part := range []string{"Open to the tailnet", "DNS of the tailnet:", "Restarts"} {
		if strings.Contains(text, part) {
			t.Errorf("%q is not known:\n%s", part, text)
		}
	}
}

func TestSpan(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Second: "0s", 12 * time.Second: "12s", 5*time.Minute + 59*time.Second: "5m",
		2*time.Hour + 14*time.Minute: "2h14m", 76 * time.Hour: "3d4h",
	} {
		if got := span(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}

func TestLive(t *testing.T) {
	_, controlURL := control(t)
	root := tempRoot(t)
	start(t, root)
	c := connect(t, root)
	a := c.add("one", controlURL)
	var l protocol.Live
	c.must(protocol.MethodAccountLive, protocol.AccountParams{ID: a.ID}, &l)
	if l.Wanted || l.Process != protocol.ProcessStopped || l.Started != 0 || l.Network != nil || l.Problem != "" {
		t.Errorf("before the start: %+v", l)
	}
	c.start(a.ID)
	l = protocol.Live{}
	c.must(protocol.MethodAccountLive, protocol.AccountParams{ID: a.ID}, &l)
	if !l.Wanted || l.Process != protocol.ProcessRunning || time.Since(time.Unix(l.Started, 0)).Abs() > time.Minute {
		t.Errorf("after the start: %+v", l)
	}
	c.wantCode(protocol.CodeNotFound, protocol.MethodAccountLive, protocol.AccountParams{ID: "none"})
}
