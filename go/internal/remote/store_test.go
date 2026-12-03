package remote

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const secret = "a-secret-token"

func record(node string, id Identity) Record {
	return Record{protocol.RemoteDevice{Node: node, Name: node, Class: "owner"}, id, secret}
}

func openStore(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func put(t *testing.T, s *Store, r Record) {
	t.Helper()
	if err := s.Put(r); err != nil {
		t.Fatal(err)
	}
}

func TestStore(t *testing.T) {
	dir, me := t.TempDir(), Identity{"nSELF", "https://one.example"}
	s := openStore(t, dir)
	if l := s.List(); l.Devices == nil || len(l.Devices) != 0 || l.Problem != "" || s.Count() != 0 {
		t.Errorf("at first: %+v", l)
	}
	// These differ only in their case, which some file systems ignore.
	for _, node := range []string{"nAb", "nAB"} {
		put(t, s, record(node, me))
	}
	files, err := os.ReadDir(filepath.Join(dir, "remote"))
	if err != nil || len(files) != 2 {
		t.Fatalf("%v, %v", files, err)
	}
	for _, f := range files {
		info, err := f.Info()
		if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, %v", f.Name(), info.Mode(), err)
		}
	}
	if b, err := json.Marshal(s.List()); err != nil || strings.Contains(string(b), secret) || strings.Contains(string(b), "nSELF") {
		t.Errorf("the list has what it must not have: %v", err)
	}
	s = openStore(t, dir) // another layer
	if r, err := s.Get("nAb", me); err != nil || r.Token != secret || r.Node != "nAb" || s.Count() != 2 {
		t.Errorf("read again: %q, %d, %v", r.Node, s.Count(), err)
	}
	_, err = s.Get("nOTHER", me)
	wantCode(t, "another device", err, protocol.RemoteNotPaired, false)
	_, err = s.Get("../x", me)
	wantCode(t, "not a device", err, protocol.RemoteNoPeer, false)

	// An answer to an old token does not delete the new one.
	newer := record("nAb", me)
	newer.Token = "a-newer-token"
	put(t, s, newer)
	if err := s.Remove("nAb", secret); err != nil || s.Count() != 2 {
		t.Errorf("removed a newer one: %d, %v", s.Count(), err)
	}
	if err := s.Remove("nAb", newer.Token); err != nil || s.Count() != 1 {
		t.Errorf("not removed: %d, %v", s.Count(), err)
	}
	if token, err := s.Token("nAb"); err != nil || token != "" {
		t.Errorf("still there: %v", err)
	}
	if err := s.Clear(); err != nil || s.Count() != 0 {
		t.Errorf("not cleared: %d, %v", s.Count(), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "remote")); !os.IsNotExist(err) {
		t.Errorf("after Clear: %v", err)
	}
}

// With another identity, or on another control server, the same IDs are other
// devices.
func TestStoreKeepsOneIdentity(t *testing.T) {
	me := Identity{"nSELF", "https://one.example"}
	for _, now := range []Identity{{"nOTHER", me.Control}, {me.Self, "https://two.example"}, {}} {
		s := openStore(t, t.TempDir())
		put(t, s, record("nOLD", me))
		_, err := s.Get("nOLD", now)
		wantCode(t, "another identity", err, protocol.RemoteNotPaired, false)
		if s.Count() != 0 {
			t.Errorf("%+v: the token is still there", now)
		}
		put(t, s, record("nOLD", me))
		put(t, s, record("nOLD2", me))
		if now.Self != "" {
			put(t, s, record("nNEW", now))
		}
		deleted, err := s.Keep(now)
		if err != nil || deleted != 2 {
			t.Errorf("%+v: deleted %d, %v", now, deleted, err)
		}
		for _, d := range s.List().Devices {
			if d.Node != "nNEW" {
				t.Errorf("%+v: %s was kept", now, d.Node)
			}
		}
	}
}

func TestStoreAfterTrouble(t *testing.T) {
	dir, me := t.TempDir(), Identity{"nSELF", ""}
	s := openStore(t, dir)
	put(t, s, record("nGOOD", me))
	put(t, s, record("nBAD", me))
	left := filepath.Join(dir, "remote", ".tmp-123")
	for path, text := range map[string]string{s.path("nBAD"): `{"token":"` + secret, left: secret} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s = openStore(t, dir)
	if _, err := os.Stat(left); !os.IsNotExist(err) {
		t.Errorf("a part of a save is still there: %v", err)
	}
	l := s.List()
	if len(l.Devices) != 1 || !strings.Contains(l.Problem, "damaged") || strings.Contains(l.Problem, secret) {
		t.Errorf("got %d devices and the problem %q", len(l.Devices), l.Problem)
	}
	_, err := s.Get("nBAD", me)
	wantCode(t, "a damaged one", err, protocol.RemoteNotPaired, false)
	if s.Count() != 1 {
		t.Errorf("%d pairings", s.Count())
	}

	// A file of one device is never another one's.
	if err := os.Rename(s.path("nGOOD"), s.path("nOTHER")); err != nil {
		t.Fatal(err)
	}
	_, err = s.Get("nOTHER", me)
	wantCode(t, "another one's file", err, protocol.RemoteNotPaired, false)

	// The account was removed while the device answered.
	gone := openStore(t, filepath.Join(dir, "gone"))
	if err := gone.Put(record("nNEW", me)); err == nil {
		t.Error("saved for an account that is gone")
	}
	if _, err := os.Stat(filepath.Join(dir, "gone")); !os.IsNotExist(err) {
		t.Errorf("the account's folder is back: %v", err)
	}
}
