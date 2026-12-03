package account

import (
	"slices"
	"strings"
	"testing"
)

func TestPACPortStaysReserved(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	free := func(int) error { return nil }
	one, err := s.Add("one", "", free)
	if err != nil {
		t.Fatal(err)
	}
	two, err := s.Add("two", "", free)
	if err != nil {
		t.Fatal(err)
	}
	port, err := s.FreePort(free)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetPAC(one.ID, Settings{PACPort: port, PACOn: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPAC(two.ID, Settings{PACPort: port}); err == nil {
		t.Fatal("two accounts share a PAC port")
	}
	for _, id := range []string{one.ID, two.ID} {
		if _, err := s.ChoosePorts(id, &port, nil, free); err == nil || !strings.Contains(err.Error(), "PAC") {
			t.Fatalf("proxy can take PAC port: %v", err)
		}
	}
	if err := s.SetPAC(one.ID, Settings{PACPort: port}); err != nil {
		t.Fatal(err)
	}
	a, err := s.get(one.ID)
	if err != nil || !slices.Contains(a.AllPorts(), port) || !s.taken()[port] {
		t.Fatalf("off PAC lost port: %+v %v", a, err)
	}
	if err := s.SetPAC(one.ID, Settings{PACPort: port + 1}); err == nil {
		t.Fatal("PAC port changed")
	}
	if err := s.SetPAC(two.ID, Settings{PACOn: true}); err == nil {
		t.Fatal("PAC is on without a port")
	}
}
