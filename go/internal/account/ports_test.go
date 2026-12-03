package account

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	idA = "aaaaaaaaaaaa"
	idB = "bbbbbbbbbbbb"
	idC = "cccccccccccc" // is removed
)

func portStore(t *testing.T) *Store {
	t.Helper()
	s := &Store{path: filepath.Join(t.TempDir(), "accounts.json")}
	list := []Account{
		{ID: idA, Name: "one", SocksPort: 41001, HTTPPort: 41002, Enabled: true},
		{ID: idB, Name: "two", SocksPort: 41003, HTTPPort: 41004}, // stopped
	}
	closed := []ClosedPort{{41010, idA}, {41011, idB}, {41012, idC}}
	if err := s.saveWith(list, closed); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCheckPorts(t *testing.T) {
	asked := 0
	busy := func(port int) error {
		asked++
		if port == 41020 {
			return fmt.Errorf("port %d is in use by python3", port)
		}
		return nil
	}
	p := func(n int) *int { return &n }
	for _, tt := range []struct {
		name        string
		socks, http *int
		want        Ports
		wrong       []string
		asked       int
	}{
		{"nothing", nil, nil, Ports{41001, 41002}, nil, 0},
		{"the same, its own tailscaled has them", p(41001), p(41002), Ports{41001, 41002}, nil, 0},
		{"one", p(1080), nil, Ports{1080, 41002}, nil, 1},
		{"the limits", p(1024), p(65535), Ports{1024, 65535}, nil, 2},
		{"they change places", p(41002), p(41001), Ports{41002, 41001}, nil, 0},
		{"one gets the other's, which moves", p(41002), p(1080), Ports{41002, 1080}, nil, 1},
		{"its own old one", nil, p(41010), Ports{41001, 41010}, nil, 1},
		{"too low", p(1023), nil, Ports{}, []string{"1023", "1024", "65535"}, 0},
		{"too high", nil, p(65536), Ports{}, []string{"65536"}, 0},
		{"negative", nil, p(-1), Ports{}, []string{"-1"}, 0},
		{"both the same", p(1080), p(1080), Ports{}, []string{"1080", "same"}, 0},
		{"the same as the other one", p(41002), nil, Ports{}, []string{"41002", "same"}, 0},
		{"a stopped account's", p(41003), nil, Ports{}, []string{"41003", `"two"`}, 0},
		{"a stopped account's, HTTP", nil, p(41004), Ports{}, []string{"41004", `"two"`}, 0},
		{"another account's old one", p(41011), nil, Ports{}, []string{"41011", `"two"`, "three minutes"}, 0},
		{"a removed account's", p(41012), nil, Ports{}, []string{"41012", "removed"}, 0},
		{"a busy one", nil, p(41020), Ports{}, []string{"41020", "python3"}, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := portStore(t)
			asked = 0
			got, err := s.ChoosePorts(idA, tt.socks, tt.http, busy)
			if asked != tt.asked {
				t.Errorf("asked about %d ports, want %d", asked, tt.asked)
			}
			if tt.wrong == nil && (err != nil || got != tt.want) {
				t.Fatalf("got %+v, %v, want %+v", got, err, tt.want)
			}
			if a, err := s.get(idA); err != nil || a.Ports() != (Ports{41001, 41002}) {
				t.Errorf("ChoosePorts has changed something: %+v, %v", a, err)
			}
			if tt.wrong == nil {
				return
			}
			for _, text := range tt.wrong {
				if err == nil || !strings.Contains(err.Error(), text) {
					t.Errorf("no %s in %v", text, err)
				}
			}
			// The same when it is recorded: there may be another client.
			before := s.List()
			if got != (Ports{}) {
				if err := s.SetPorts(idA, got, busy); err == nil || !slices.Equal(s.List(), before) {
					t.Errorf("it was recorded: %v, %+v", err, s.List())
				}
			}
		})
	}
}

// Automatic ports are only chosen if the user asks. They are free, and nobody
// has or had them.
func TestAutomaticPorts(t *testing.T) {
	s := portStore(t)
	zero, fixed := 0, 1080
	refused := 0
	got, err := s.ChoosePorts(idA, &zero, &zero, func(port int) error {
		if refused == 0 { // as if the system's list knew more
			refused = port
			return errors.New("busy")
		}
		return nil
	})
	if err != nil || got.Socks == got.HTTP || got.Socks == refused || got.HTTP == refused || refused == 0 || s.taken()[got.Socks] || s.taken()[got.HTTP] {
		t.Errorf("got %+v, %v, and %d was busy", got, err, refused)
	}
	free := func(int) error { return nil }
	if got, err := s.ChoosePorts(idA, &fixed, &zero, free); err != nil || got.Socks != fixed || got.HTTP < minPort {
		t.Errorf("only HTTP: %+v, %v", got, err)
	}
	busy := func(port int) error { return fmt.Errorf("port %d is busy", port) }
	if got, err := s.ChoosePorts(idA, &zero, nil, busy); err == nil || !strings.Contains(err.Error(), "no free port") {
		t.Errorf("without a free port: %+v, %v", got, err)
	}
	if _, err := s.ChoosePorts(idC, &zero, nil, free); err == nil {
		t.Error("an unknown account got ports")
	}
}

func notBusy(int) error { return nil }

// takenBut are all ports that could be chosen, without these.
func takenBut(ports ...int) map[int]bool {
	taken := map[int]bool{}
	for port := firstAutoPort; port <= lastAutoPort; port++ {
		taken[port] = !slices.Contains(ports, port)
	}
	return taken
}

// No port is chosen that a system hands out by itself, or a well-known one.
// Each is tried once, and another run has another order.
func TestAutoPortRange(t *testing.T) {
	if firstAutoPort < minPort || lastAutoPort >= 30000 {
		t.Errorf("the range from %d to %d meets others", firstAutoPort, lastAutoPort)
	}
	run := func() (asked []int) {
		_, err := freePort(map[int]bool{}, func(port int) error {
			asked = append(asked, port)
			return errors.New("made-up reason")
		})
		if err == nil || !strings.Contains(err.Error(), "no free port") || !strings.Contains(err.Error(), "made-up reason") {
			t.Errorf("without a free port: %v", err)
		}
		for _, port := range asked {
			if port < firstAutoPort || port > lastAutoPort || slices.Contains(knownPorts, port) {
				t.Errorf("port %d could be chosen", port)
			}
		}
		different := slices.Compact(slices.Sorted(slices.Values(asked)))
		if len(asked) == 0 || len(asked) > autoPortTries || len(different) != len(asked) {
			t.Errorf("asked %d times about %d ports, want each once and at most %d", len(asked), len(different), autoPortTries)
		}
		return asked
	}
	if a, b := run(), run(); slices.Equal(a, b) {
		t.Errorf("both runs have the same order: %v", a)
	}

	for _, port := range knownPorts {
		if port < firstAutoPort || port > lastAutoPort {
			t.Errorf("port %d is not in the range anyway", port)
		}
		if _, err := freePort(takenBut(port), notBusy); err == nil {
			t.Errorf("the well-known port %d was chosen", port)
		}
	}
	if port, err := freePort(takenBut(), notBusy); err == nil {
		t.Errorf("port %d was chosen, but an account has it", port)
	}
}

// A new account gets its ports from the range too, and busy is asked. Other
// accounts keep theirs, wherever they are.
func TestPortsOfANewAccount(t *testing.T) {
	s := portStore(t)
	before, refused, asked := s.List(), 0, map[int]bool{}
	for n := range 20 {
		used := s.taken()
		a, err := s.Add("new", "", func(port int) error {
			asked[port] = true
			if refused == 0 {
				refused = port
				return errors.New("busy")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if a.SocksPort == a.HTTPPort {
			t.Errorf("both proxies have port %d", a.SocksPort)
		}
		for _, port := range []int{a.SocksPort, a.HTTPPort} {
			if port < firstAutoPort || port > lastAutoPort || used[port] || !asked[port] || port == refused {
				t.Errorf("port %d: used %v, asked %v, and %d was busy", port, used[port], asked[port], refused)
			}
		}
		if n%2 == 1 { // then its ports are closed ones
			if err := s.Remove(a.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	again, err := Open(filepath.Dir(s.path))
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range [][]Account{s.List(), again.List()} {
		if !slices.Equal(list[:len(before)], before) {
			t.Errorf("the other accounts are %+v, were %+v", list[:len(before)], before)
		}
	}

	list := s.List()
	_, err = s.Add("new", "", func(int) error { return errors.New("made-up reason") })
	if err == nil || !strings.Contains(err.Error(), "made-up reason") || !slices.Equal(s.List(), list) {
		t.Errorf("without a free port: %v, %+v", err, s.List())
	}
}

// A port where something listens is not chosen, whatever busy knows. A
// program at ::1 would get connections that are meant for the proxy.
func TestOnlyFreePorts(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "::1"} {
		t.Run(host, func(t *testing.T) {
			if host == "::1" {
				ln, err := net.Listen("tcp", "[::1]:0")
				if err != nil {
					t.Skip("NOT CHECKED: there is no IPv6 here:", err)
				}
				ln.Close()
			}
			port, err := freePort(map[int]bool{}, notBusy)
			if err != nil {
				t.Fatal(err)
			}
			ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			if _, err := freePort(takenBut(port), notBusy); err == nil {
				t.Errorf("port %d was chosen, but something listens there", port)
			}
			ln.Close()
			if got, err := freePort(takenBut(port), notBusy); err != nil || got != port {
				t.Errorf("CONTROL, when it is free: %d, %v, want %d", got, err, port)
			}
		})
	}
}

// The new ports and the closed old ones are one write, also when they change
// places or one is taken back.
func TestSetPorts(t *testing.T) {
	s := portStore(t)
	free := func(int) error { return nil }
	first := s.Closed()
	for _, step := range []struct {
		ports Ports
		added []ClosedPort
	}{
		{Ports{41002, 41001}, nil},
		{Ports{1080, 41001}, []ClosedPort{{41002, idA}}},
		{Ports{41002, 41010}, []ClosedPort{{41001, idA}, {1080, idA}}}, // two old ones again
		{Ports{1080, 41001}, nil},                                      // all of them stay
	} {
		if err := s.SetPorts(idA, step.ports, free); err != nil {
			t.Fatal(err)
		}
		again, err := Open(filepath.Dir(s.path)) // what the next layer finds after a crash
		if err != nil {
			t.Fatal(err)
		}
		a, err := again.get(idA)
		if err != nil || a.Ports() != step.ports || !a.Enabled {
			t.Errorf("recorded %+v, %v, want %+v", a, err, step.ports)
		}
		for _, c := range append(first, step.added...) {
			if !slices.Contains(again.Closed(), c) {
				t.Errorf("after %+v: %+v is not closed any more: %+v", step.ports, c, again.Closed())
			}
		}
		first = again.Closed()
	}
	if len(first) != 6 {
		t.Errorf("closed: %+v", first)
	}
	// It is checked again: the other account has got the port meanwhile.
	if err := s.SetPorts(idB, Ports{1080, 41004}, free); err == nil || !strings.Contains(err.Error(), `"one"`) {
		t.Errorf("two accounts have the same port: %v", err)
	}
}
