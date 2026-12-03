package admin

import (
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const keptToken = "tskey-api-kMADEUP1CNTRL-onlyForTests"

type keptRig struct {
	t     *testing.T
	root  string
	store *fakePasswordStore
	c     *Console
	id    string
}

func yes() *bool { v := true; return &v }
func no() *bool  { v := false; return &v }

func newKeptRig(t *testing.T) *keptRig {
	t.Helper()
	r := &keptRig{t: t, root: t.TempDir(), store: &fakePasswordStore{}}
	r.restart()
	all, err := r.c.Save(protocol.AdminProfileParams{Name: "Kept", Kind: protocol.AdminToken})
	if err != nil {
		t.Fatal(err)
	}
	r.id = all.Profiles[0].ID
	return r
}

// restart is a new layer: the memory is empty, the files and the store stay.
func (r *keptRig) restart() {
	r.c = New(r.root, &fakeHost{}, []string{})
	r.c.kept.store = r.store
}

func (r *keptRig) view() protocol.AdminProfile {
	r.t.Helper()
	all, err := r.c.Profiles()
	if err != nil || len(all.Profiles) != 1 {
		r.t.Fatal("no profile list", err)
	}
	return all.Profiles[0]
}

func (r *keptRig) save(keep *bool) error {
	p := r.view()
	_, err := r.c.Save(protocol.AdminProfileParams{
		Profile: r.id, Name: p.Name, Kind: p.Kind, URL: p.URL, Tailnet: p.Tailnet, KeepSecret: keep,
	})
	return err
}

func (r *keptRig) secret() {
	r.t.Helper()
	if _, err := r.c.SetSecret(r.id, keptToken); err != nil {
		r.t.Fatal(err)
	}
}

func (r *keptRig) inStore() bool {
	for _, v := range r.store.values {
		if strings.Contains(v, keptToken) {
			return true
		}
	}
	return false
}

func TestKeptOffByDefault(t *testing.T) {
	r := newKeptRig(t)
	r.secret()
	if r.view().KeepSecret || len(r.store.values) != 0 {
		t.Fatal("a secret went to the store without the setting")
	}
	r.restart()
	if v := r.view(); v.Secret || v.Problem != "" {
		t.Fatal("the secret survived a restart without the setting")
	}
}

func TestKeptOnSurvivesRestart(t *testing.T) {
	r := newKeptRig(t)
	r.secret()
	if err := r.save(yes()); err != nil {
		t.Fatal(err)
	}
	if !r.view().KeepSecret || !r.inStore() {
		t.Fatal("the memory's secret was not kept")
	}
	r.restart()
	if v := r.view(); !v.KeepSecret || !v.Secret || v.Problem != "" {
		t.Fatal("the kept secret was not read again")
	}
	// A new token replaces the kept one.
	const next = "tskey-api-kMADEUP2CNTRL-secondOne"
	if _, err := r.c.SetSecret(r.id, next); err != nil {
		t.Fatal(err)
	}
	if r.inStore() || !strings.Contains(r.store.values[r.id], next) {
		t.Fatal("a new token was not kept")
	}
	// An old client that does not send the field changes nothing.
	if err := r.save(nil); err != nil || !r.view().KeepSecret || len(r.store.values) == 0 {
		t.Fatal("a missing field changed the setting")
	}
}

func TestKeptOnWithoutSecretKeepsTheNextOne(t *testing.T) {
	r := newKeptRig(t)
	if err := r.save(yes()); err != nil || len(r.store.values) != 0 {
		t.Fatal("nothing should be written yet", err)
	}
	r.secret()
	if !r.inStore() {
		t.Fatal("the entered token was not kept")
	}
}

func TestKeptOffAndRemovalDelete(t *testing.T) {
	r := newKeptRig(t)
	r.secret()
	if err := r.save(yes()); err != nil {
		t.Fatal(err)
	}
	if err := r.save(no()); err != nil || len(r.store.values) != 0 || r.view().KeepSecret {
		t.Fatal("turning it off did not delete the entry")
	}
	if err := r.save(yes()); err != nil || !r.inStore() {
		t.Fatal(err)
	}
	if _, err := r.c.Remove(r.id); err != nil || len(r.store.values) != 0 {
		t.Fatal("removing the profile left the entry", err)
	}
}

func TestKeptSocksPasswordFollowsTheSetting(t *testing.T) {
	r := newKeptRig(t)
	p := protocol.AdminProfileParams{
		Profile: r.id, Name: "Kept", Kind: protocol.AdminToken, Via: protocol.AdminViaSocks,
		SocksAddress: "127.0.0.1:1080", SocksUser: "u", KeepSecret: yes(),
	}
	if _, err := r.c.Save(p); err != nil {
		t.Fatal(err)
	}
	if _, err := r.c.SetSocksPassword(protocol.AdminSocksPasswordParams{Profile: r.id, Address: p.SocksAddress, User: "u", Password: "pw-made-up"}); err != nil {
		t.Fatal(err)
	}
	if v := r.store.values[socksSecret(r.id)]; !strings.Contains(v, "pw-made-up") {
		t.Fatal("the proxy password was not kept")
	}
	r.restart()
	if !r.view().SocksPassword {
		t.Fatal("the proxy password was not read again")
	}
	// Another proxy address: the old password is forgotten, also in the store.
	p.SocksAddress = "127.0.0.1:1081"
	p.KeepSecret = nil
	if _, err := r.c.Save(p); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.store.values[socksSecret(r.id)]; ok || r.view().SocksPassword {
		t.Fatal("a password stayed for another proxy")
	}
}

func TestKeptRefusingStoreIsVisible(t *testing.T) {
	r := newKeptRig(t)
	r.secret()
	r.store.refused = true
	// Turning on: refused, and the setting stays off.
	err := r.save(yes())
	if err == nil || !strings.Contains(err.Error(), "store refused") || r.view().KeepSecret {
		t.Fatal("a refusal to keep was hidden", err)
	}
	r.store.refused = false
	if err := r.save(yes()); err != nil {
		t.Fatal(err)
	}
	r.store.refused = true
	// Turning off: the setting is off anyway, with a warning that says what to delete.
	all, err := r.c.Save(protocol.AdminProfileParams{Profile: r.id, Name: "Kept", Kind: protocol.AdminToken, KeepSecret: no()})
	if err != nil || all.Profiles[0].KeepSecret || !strings.Contains(all.Left, "store refused") || !strings.Contains(all.Left, storeService+"/"+r.id) {
		t.Fatalf("turning off was blocked or the warning is missing: %v %q", err, all.Left)
	}
	if _, err := r.c.Save(protocol.AdminProfileParams{Profile: r.id, Name: "Kept", Kind: protocol.AdminToken, KeepSecret: yes()}); err == nil {
		t.Fatal("turning on while the store refuses was hidden")
	}
	r.store.refused = false
	if err := r.save(yes()); err != nil {
		t.Fatal(err)
	}
	r.store.refused = true
	// Removal is never blocked by the store, and says what was left.
	all, err = r.c.Remove(r.id)
	if err != nil || len(all.Profiles) != 0 || !strings.Contains(all.Left, "store refused") {
		t.Fatalf("removal was blocked or the warning is missing: %v %q", err, all.Left)
	}
	if again, _ := r.c.Profiles(); again.Left != "" {
		t.Fatal("the warning is not once")
	}
	r.store.refused = false
	r.id = ""
	if all, err = r.c.Save(protocol.AdminProfileParams{Name: "Kept", Kind: protocol.AdminToken, KeepSecret: yes()}); err != nil {
		t.Fatal(err)
	}
	r.id = all.Profiles[0].ID
	r.secret()
	r.store.refused = true
	// A new token while the store refuses: the error is returned.
	if _, err := r.c.SetSecret(r.id, keptToken); err == nil || !strings.Contains(err.Error(), "store refused") {
		t.Fatal("a refusal to write was hidden")
	}
	// Reading after a restart: a reason, not "no token".
	r.restart()
	v := r.view()
	if v.Secret || !strings.Contains(v.Problem, "store refused") {
		t.Fatalf("a refusal to read was hidden: %q", v.Problem)
	}
	if _, err := r.c.session(r.id); err == nil || !strings.Contains(err.Error(), "store refused") {
		t.Fatal("a session started without a reason")
	}
}

func TestKeptMismatchedServerIsRefused(t *testing.T) {
	r := newKeptRig(t)
	r.secret()
	if err := r.save(yes()); err != nil {
		t.Fatal(err)
	}
	// Somebody changed the profile's file to another tailnet.
	r.c.mu.Lock()
	r.c.profiles[0].Tailnet = "other.example"
	err := r.c.store(r.c.profiles)
	r.c.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	r.restart()
	v := r.view()
	if v.Secret || !strings.Contains(v.Problem, "another server") {
		t.Fatalf("a secret for another server was used: %q", v.Problem)
	}
	// Through the layer's own change the entry is deleted instead.
	r = newKeptRig(t)
	r.secret()
	if err := r.save(yes()); err != nil {
		t.Fatal(err)
	}
	p := r.view()
	if _, err := r.c.Save(protocol.AdminProfileParams{Profile: r.id, Name: p.Name, Kind: p.Kind, Tailnet: "other.example"}); err != nil {
		t.Fatal(err)
	}
	if len(r.store.values) != 0 || !r.view().KeepSecret {
		t.Fatal("a secret stayed for another tailnet, or the setting was lost")
	}
}
