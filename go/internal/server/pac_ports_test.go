package server

import (
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
)

func TestPACPortCannotBeOpenedToTailnet(t *testing.T) {
	store, err := account.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	free := func(int) error { return nil }
	a, err := store.Add("one", "", free)
	if err != nil {
		t.Fatal(err)
	}
	port, err := store.FreePort(free)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPAC(a.ID, account.Settings{PACPort: port}); err != nil {
		t.Fatal(err)
	}
	s := &Server{store: store}
	if err := s.checkOpenPorts([]account.Port{{Number: port}}); err == nil {
		t.Fatal("PAC port can be opened to the tailnet")
	}
	if err := s.checkOpenPorts([]account.Port{{Number: port, UDP: true}}); err != nil {
		t.Fatalf("unrelated UDP port refused: %v", err)
	}
}
