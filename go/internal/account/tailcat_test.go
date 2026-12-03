package account

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"tailscale.com/tailcfg"
)

func TestTailcats(t *testing.T) {
	root := t.TempDir()
	open := func() *Tailcats {
		t.Helper()
		s, err := OpenTailcats(root)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	one := Tailcat{
		ID: NewID(), Name: "One", Kind: "client", Enabled: true, Approved: "x", Secret: "ABC234", Region: 3,
		Relay: &tailcfg.DERPRegion{RegionID: 3, Nodes: []*tailcfg.DERPNode{{HostName: "derp.lan"}}}, Forwards: "8080, 81:80", Socks: 1080,
	}
	two := Tailcat{ID: NewID(), Name: "Two", Kind: "client", Socks: 1081}
	s := open()
	for _, n := range []Tailcat{one, two} {
		if err := s.Put(n); err != nil {
			t.Fatal(err)
		}
	}
	if got := open().List(); !reflect.DeepEqual(got, []Tailcat{one, two}) {
		t.Errorf("read again: %+v", got)
	}
	if got := one.Listens(); !slices.Equal(got, []int{8080, 81, 1080}) {
		t.Errorf("its ports: %v", got)
	}
	two.Name = "Other"
	if err := s.Put(two); err != nil || len(s.List()) != 2 {
		t.Errorf("%+v, %v", s.List(), err)
	}
	for n, wrong := range []Tailcat{
		{ID: "../x", Name: "x"},
		{ID: one.ID, Forwards: "0"},
		{ID: one.ID, Socks: 65536},
		{ID: one.ID, Secret: "../x"},
	} {
		if err := s.Put(wrong); err == nil {
			t.Errorf("wrong %d is saved", n)
		}
	}
	if err := s.Remove(one.ID); err != nil {
		t.Fatal(err)
	}
	if got := open().List(); !reflect.DeepEqual(got, []Tailcat{two}) {
		t.Errorf("after removing one: %+v", got)
	}
	if _, err := s.Get(one.ID); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a removed one: %v", err)
	}

	// Without a list that can be understood, nobody knows the ports.
	for _, text := range []string{
		"", "{", `{"version": 2}`, `{"version": 1, "tunnels": [{"id": "x"}]}`,
		`{"version": 1, "tunnels": [{"id": "0123456789ab", "forwards": "x"}]}`,
		`{"version": 1, "tunnels": [{"id": "0123456789ab"}, {"id": "0123456789ab"}]}`,
	} {
		if err := os.WriteFile(filepath.Join(root, "tailcat.json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenTailcats(root); err == nil {
			t.Errorf("%q is taken for a list", text)
		}
	}
}

func TestTailcatSecrets(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	secret, socks := TailcatSecret{Address: "tcx", Key: "privkey:x"}, TailcatSocks{User: "u", Password: "p"}
	first, err := WriteTailcatSecrets(dir, secret, socks)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsFunc(first, func(r rune) bool { return !isSecretName(r) }) {
		t.Errorf("the store would not take the name %q", first)
	}
	second, err := WriteTailcatSecrets(dir, TailcatSecret{Address: "tcy"}, socks)
	if err != nil || first == second {
		t.Fatalf("%q, %v", second, err)
	}
	if gotSecret, gotSocks, err := ReadTailcatSecrets(dir, first); err != nil || gotSecret != secret || gotSocks != socks {
		t.Errorf("the old ones are not there until they are cleaned up: %v", err)
	}
	half := filepath.Join(dir, ".tmp-1") // what a crash leaves
	other := filepath.Join(dir, "lock")
	for _, path := range []string{half, other} {
		if err := os.WriteFile(path, []byte("tcx"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := CleanTailcatSecrets(dir, second); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 3 {
		t.Errorf("after cleaning up: %v, %v", files, err)
	}
	if _, _, err := ReadTailcatSecrets(dir, first); err == nil {
		t.Error("the old ones are still there")
	}
	if got, _, err := ReadTailcatSecrets(dir, second); err != nil || got.Address != "tcy" {
		t.Errorf("the new ones: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, tailcatSocksName+second), []byte("{secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _, err := ReadTailcatSecrets(dir, second); err == nil || strings.Contains(err.Error(), "{secret") || got != (TailcatSecret{}) {
		t.Errorf("damaged ones: %v", err)
	}
	if err := CleanTailcatSecrets(dir, ""); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Errorf("after removing all: %v, %v", files, err)
	}
}
