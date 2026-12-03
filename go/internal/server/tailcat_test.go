package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/cat"
	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"tailscale.com/tstest/integration"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
)

// These tests run the real tailsocks-cat. Its relay, STUN and the list of
// relays are on this computer. There is no tailscaled.

// buildTailcat builds it with the tags of build-layer.sh. On a computer
// without Go, such as with windows-kit.sh, TAILSOCKS_CAT is a built one.
func buildTailcat(t *testing.T) string {
	t.Helper()
	if path := os.Getenv("TAILSOCKS_CAT"); path != "" {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("TAILSOCKS_CAT: %v", err)
		}
		return path
	}
	path := filepath.Join(t.TempDir(), "tailsocks-cat")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	build := exec.Command("go", "build", "-tags", "ts_omit_clientupdate,ts_omit_captiveportal,ts_omit_webclient,ts_omit_ssh", "-o", path,
		"github.com/bropines/tailsocks-desktop/go/cmd/tailsocks-cat")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return path
}

// catTest is a data folder, and what its layers need.
type catTest struct {
	t       *testing.T
	root    string
	program string
	site    string
	asked   atomic.Int32 // how often the list of relays was asked for
}

func newCatTest(t *testing.T) *catTest {
	integ.Need(t)
	t.Helper()
	ct := &catTest{t: t, root: t.TempDir(), program: buildTailcat(t)}
	derp := integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1")
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		ct.asked.Add(1)
		json.NewEncoder(w).Encode(derp)
	}))
	t.Cleanup(site.Close)
	ct.site = site.URL
	t.Cleanup(func() {
		files, _ := filepath.Glob(filepath.Join(ct.root, "tailcat", "*", "process.json"))
		for _, f := range files {
			if id := readPID(f); id.PID > 0 {
				if err := id.Stop(5 * time.Second); err != nil {
					t.Errorf("stopping the process of %s: %v", f, err)
				}
			}
		}
	})
	return ct
}

func readPID(path string) (id proc.ID) {
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &id)
	}
	return id
}

func noTUN() *fakeTUN { return &fakeTUN{dialErr: &net.OpError{Op: "dial", Err: fs.ErrNotExist}} }

func (ct *catTest) layer(host TUNHost) (*layer, *conn) {
	ct.t.Helper()
	program, err := os.Executable()
	if err != nil {
		ct.t.Fatal(err)
	}
	l := &layer{done: make(chan error, 1), log: new(logBuf)}
	l.s, err = New(Options{
		Root: ct.root, Tailscaled: program, Version: "test", Logf: l.log.logf, TUN: host,
		Tailcat: ct.program, TailcatMap: ct.site,
	})
	if err != nil {
		ct.t.Fatal(err)
	}
	go func() { l.done <- l.s.Serve() }()
	ct.t.Cleanup(func() {
		if ct.t.Failed() {
			ct.t.Logf("layer log:\n%s", l.log)
		}
		l.close(ct.t)
	})
	return l, connect(ct.t, ct.root)
}

func (ct *catTest) pid(id string) int {
	return readPID(filepath.Join(ct.root, "tailcat", id, "process.json")).PID
}

// identity is an address with the number of the local relay. Nobody has it.
func (ct *catTest) identity(l *layer) (k cat.ServerKey) {
	ct.t.Helper()
	if err := l.s.tailcat.cfg.Tool(ct.t.Context(), cat.Create, cat.LookupRequest{Map: ct.site}, &k); err != nil {
		ct.t.Fatal(err)
	}
	return k
}

func (c *conn) untilTunnel(what, id string, ok func(protocol.TailcatTunnel) bool) protocol.TailcatTunnel {
	c.t.Helper()
	limit := time.Now().Add(60 * time.Second)
	for {
		var last protocol.TailcatTunnel
		if c.snap.Tailcat != nil {
			for _, t := range c.snap.Tailcat.Tunnels {
				if t.ID == id {
					if last = t; ok(t) {
						return t
					}
				}
			}
		}
		if _, more := c.read(limit); !more {
			c.t.Fatalf("%s: never came, the tunnel is %+v: %v", what, last, c.in.Err())
		}
	}
}

func is(state string) func(protocol.TailcatTunnel) bool {
	return func(t protocol.TailcatTunnel) bool { return t.State == state }
}

func (c *conn) save(p protocol.TailcatSettings) string {
	c.t.Helper()
	var out protocol.TailcatParams
	c.must(protocol.MethodTailcatSave, p, &out)
	return out.ID
}

func (c *conn) plan(id string) (p protocol.TailcatPlan) {
	c.t.Helper()
	c.must(protocol.MethodTailcatAsk, protocol.TailcatParams{ID: id}, &p)
	return p
}

// startTunnel says yes to what is true now.
func (c *conn) startTunnel(id string) {
	c.t.Helper()
	c.must(protocol.MethodTailcatStart, protocol.TailcatStartParams{ID: id, Token: c.plan(id).Token}, nil)
}

// eventually looks again and again: for what comes with no event.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s: never", what)
		}
	}
}

func localPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func at(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

func TestTailcat(t *testing.T) {
	ct := newCatTest(t)
	l1, c := ct.layer(noTUN())
	k := ct.identity(l1)
	asked := ct.asked.Load()
	if asked == 0 {
		t.Fatal("CONTROL: the list of relays is not counted")
	}

	// An account whose daemon would follow its policy.
	acc := c.add("Home", "http://127.0.0.1:1")
	policyFile := filepath.Join(l1.s.cfg.Dir(acc.ID), "tailnet-reach")
	if err := os.MkdirAll(filepath.Dir(policyFile), 0o700); err != nil {
		t.Fatal(err)
	}
	closed := func(port int) bool {
		b, err := os.ReadFile(policyFile)
		return err == nil && strings.Contains(string(b), "close tcp "+strconv.Itoa(port)+"\n")
	}

	port, socks := localPort(t), localPort(t)
	settings := protocol.TailcatSettings{Name: "Server", Kind: protocol.TailcatClient, Address: k.Address, Forwards: strconv.Itoa(port) + ":80", Socks: socks}
	id := c.save(settings)
	tunnel := c.untilTunnel("it is stopped", id, is(protocol.TailcatStopped))
	if len(tunnel.Forwards) != 1 || tunnel.Forwards[0] != (protocol.TailcatForward{From: at(port), To: "80"}) || tunnel.Socks != at(socks) || tunnel.Relays != nil {
		t.Errorf("the tunnel: %+v", tunnel)
	}
	if !closed(port) || !closed(socks) {
		t.Error("the ports of a new tunnel are not closed to the tailnet")
	}
	if dials(at(port)) || ct.pid(id) != 0 {
		t.Error("it was started by saving it")
	}
	var got protocol.TailcatSettings
	c.must(protocol.MethodTailcatGet, protocol.TailcatParams{ID: id}, &got)
	want := settings
	want.ID, want.Address = id, ""
	if got != want {
		t.Errorf("the settings: %+v, want %+v", got, want)
	}

	// The question names the site, and asks nobody.
	p := c.plan(id)
	if p.Site != cat.Site || p.Relays != nil || p.Insecure || p.Protected != nil || p.Token == "" || len(p.Forwards) != 1 || p.Socks == "" {
		t.Errorf("the first plan: %+v", p)
	}
	for _, token := range []string{"", "x", p.Token + "x"} {
		c.wantCode(protocol.CodeState, protocol.MethodTailcatStart, protocol.TailcatStartParams{ID: id, Token: token})
	}
	if ct.asked.Load() != asked || dials(at(port)) {
		t.Error("something happened before the yes")
	}

	// A relay without the check of TLS could not be in that question. So the
	// start stops there, and also the next layer does not go on.
	c.startTunnel(id)
	tunnel = c.untilTunnel("it asks again", id, is(protocol.TailcatAsk))
	if ct.asked.Load() != asked+1 || dials(at(port)) || ct.pid(id) != 0 || len(tunnel.Relays) != 1 || !tunnel.LookedUp {
		t.Errorf("after the lookup: %+v, asked %d times", tunnel, ct.asked.Load()-asked)
	}
	l1.close(t)
	l2, c := ct.layer(noTUN())
	c.untilTunnel("it is stopped", id, is(protocol.TailcatStopped))
	if q := c.plan(id); q.Site != "" || len(q.Relays) != 1 || !q.Insecure || q.Token == p.Token {
		t.Errorf("the second plan: %+v", q)
	}
	c.wantCode(protocol.CodeState, protocol.MethodTailcatStart, protocol.TailcatStartParams{ID: id, Token: p.Token})

	c.startTunnel(id)
	eventually(t, "it listens", func() bool { return dials(at(port)) && dials(at(socks)) })
	pid := ct.pid(id)
	if pid == 0 || ct.asked.Load() != asked+1 {
		t.Errorf("process %d, asked %d times", pid, ct.asked.Load()-asked)
	}
	for _, method := range []string{protocol.MethodTailcatRemove, protocol.MethodTailcatForget} {
		c.wantCode(protocol.CodeState, method, protocol.TailcatParams{ID: id})
	}
	c.wantCode(protocol.CodeState, protocol.MethodTailcatSave, got)
	c.wantCode(protocol.CodeState, protocol.MethodTailcatStart, protocol.TailcatStartParams{ID: id, Token: c.plan(id).Token})

	// It outlives the layer, and the next one finds exactly this process.
	l2.close(t)
	if !dials(at(port)) {
		t.Error("it ended with the layer")
	}
	l3, c := ct.layer(noTUN())
	eventually(t, "the next layer finds it", func() bool { return strings.Contains(l3.log.String(), "found process "+strconv.Itoa(pid)) })

	// A crash needs no question as long as no kill switch has changed. The
	// record of the old process must not be taken for the new one.
	kill(t, pid)
	eventually(t, "it runs again", func() bool { return ct.pid(id) != pid && dials(at(port)) })
	pid = ct.pid(id)

	// With each new kill switch, and with other settings of one, it waits
	// for a new yes, and does not run.
	on := true
	for n, change := range []protocol.OptionsParams{{ID: acc.ID, KillSwitch: &on}, {ID: acc.ID, KillSwitchDNS: &on}} {
		c.must(protocol.MethodAccountOptions, change, nil)
		c.untilTunnel("it waits for an answer", id, is(protocol.TailcatAsk))
		if dials(at(port)) || dials(at(socks)) {
			t.Errorf("change %d: it still listens", n)
		}
		if n == 0 {
			l3.close(t)
			l3, c = ct.layer(noTUN())
			c.untilTunnel("the next layer asks too", id, is(protocol.TailcatAsk))
		}
		if p := c.plan(id); !slices.Equal(p.Protected, []string{"Home"}) {
			t.Errorf("the plan does not name the kill switch: %+v", p)
		}
		c.startTunnel(id)
		eventually(t, "it runs after the yes", func() bool { return dials(at(port)) })
	}

	// Copying. No secret is anywhere else.
	texts := map[string]string{}
	for _, what := range []string{protocol.TailcatCopyAddress, protocol.TailcatCopyKey, protocol.TailcatCopySocks} {
		var out protocol.TailcatSecret
		c.must(protocol.MethodTailcatCopy, protocol.TailcatCopyParams{ID: id, What: what}, &out)
		texts[what] = out.Text
	}
	c.wantCode(protocol.CodeBadRequest, protocol.MethodTailcatCopy, protocol.TailcatCopyParams{ID: id, What: "private"})
	if texts[protocol.TailcatCopyAddress] != k.Address || !strings.HasPrefix(texts[protocol.TailcatCopyKey], "nodekey:") ||
		!strings.HasPrefix(texts[protocol.TailcatCopySocks], "socks5://tailcat:") || !strings.HasSuffix(texts[protocol.TailcatCopySocks], "@"+at(socks)) {
		t.Errorf("what is copied is wrong")
	}
	saved, err := l3.s.getTailcat(id)
	if err != nil {
		t.Fatal(err)
	}
	stored, storedSocks, err := account.ReadTailcatSecrets(filepath.Join(ct.root, "tailcat", id), saved.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(texts[protocol.TailcatCopySocks], storedSocks.Password) {
		t.Error("CONTROL: the copied address has no password")
	}
	fresh := connect(t, ct.root) // what its snapshot has, without the copies
	checkNoSecrets(t, ct, map[string]string{"the snapshot": fresh.raw.String(), "the layer's log": l3.log.String()},
		k.Address, stored.Key, storedSocks.Password, texts[protocol.TailcatCopyKey])

	// A stop is final, also for the next layer. Removing takes the secrets.
	c.must(protocol.MethodTailcatStop, protocol.TailcatParams{ID: id}, nil)
	c.untilTunnel("it is stopped", id, is(protocol.TailcatStopped))
	if dials(at(port)) || !closed(port) {
		t.Error("after the stop it still listens, or its port is open to the tailnet")
	}
	l3.close(t)
	_, c = ct.layer(noTUN())
	c.untilTunnel("it stays stopped", id, is(protocol.TailcatStopped))
	if dials(at(port)) || ct.asked.Load() != asked+1 {
		t.Error("the next layer has started it, or looked for its relay")
	}
	c.must(protocol.MethodTailcatForget, protocol.TailcatParams{ID: id}, nil)
	if p := c.plan(id); p.Site != cat.Site || p.Relays != nil {
		t.Errorf("after forgetting the relay: %+v", p)
	}
	c.must(protocol.MethodTailcatRemove, protocol.TailcatParams{ID: id}, nil)
	if _, err := os.Stat(filepath.Join(ct.root, "tailcat", id)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("something is left: %v", err)
	}
	if closed(port) || closed(socks) {
		t.Error("the ports are still closed, although nothing can have them")
	}
	c.wantCode(protocol.CodeNotFound, protocol.MethodTailcatAsk, protocol.TailcatParams{ID: id})
}

// checkNoSecrets looks in texts, and in every file but the two secret ones.
func checkNoSecrets(t *testing.T, ct *catTest, texts map[string]string, secrets ...string) {
	t.Helper()
	found := 0
	err := filepath.WalkDir(filepath.Join(ct.root), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil // such as a lock on Windows
		}
		if name := d.Name(); strings.HasPrefix(name, "secret-") || strings.HasPrefix(name, "socks-") {
			found++
			if fi, err := d.Info(); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
				t.Errorf("%s: %v, %v", path, fi.Mode(), err)
			}
			return nil
		}
		texts[path] = string(b)
		return nil
	})
	if err != nil || found != 2 {
		t.Errorf("CONTROL: %d secret files were found, %v", found, err)
	}
	for where, text := range texts {
		for n, secret := range secrets {
			if secret == "" || strings.Contains(text, secret) {
				t.Errorf("%s has secret %d", where, n)
			}
		}
	}
}

// One of our tunnels serves a port of this computer, and another one goes
// there, with the real program on both sides. An unlisted client does not.
func TestTailcatServer(t *testing.T) {
	ct := newCatTest(t)
	l, c := ct.layer(noTUN())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Write([]byte("hello"))
			conn.Close()
		}
	}()
	target, here := ln.Addr().(*net.TCPAddr).Port, localPort(t)
	get := func() string {
		conn, err := net.Dial("tcp", at(here))
		if err != nil {
			return ""
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		b, _ := io.ReadAll(conn)
		return string(b)
	}

	// Without an address, and without a key, nothing starts. A new address is
	// the only thing that asks the site.
	settings := protocol.TailcatSettings{Name: "This computer", Kind: protocol.TailcatServer, Ports: strconv.Itoa(target), Access: protocol.TailcatListed}
	server := c.save(settings)
	id := protocol.TailcatParams{ID: server}
	c.wantCode(protocol.CodeState, protocol.MethodTailcatAsk, id)
	c.wantCode(protocol.CodeBadRequest, protocol.MethodTailcatCopy, protocol.TailcatCopyParams{ID: server, What: protocol.TailcatCopyKey})
	c.wantCode(protocol.CodeState, protocol.MethodTailcatCopy, protocol.TailcatCopyParams{ID: server, What: protocol.TailcatCopyAddress})
	if ct.asked.Load() != 0 {
		t.Error("the site was asked before there was a click for it")
	}
	c.must(protocol.MethodTailcatCreate, id, nil)
	tunnel := c.untilTunnel("it has an address", server, func(t protocol.TailcatTunnel) bool { return t.Address })
	if ct.asked.Load() != 1 || tunnel.State != protocol.TailcatStopped || !slices.Equal(tunnel.Targets, []string{at(target)}) || tunnel.Access != protocol.TailcatListed || tunnel.Keys != 0 {
		t.Errorf("asked %d times, %+v", ct.asked.Load(), tunnel)
	}
	if msg := c.wantCode(protocol.CodeState, protocol.MethodTailcatAsk, id); !strings.Contains(msg, "no client key") {
		t.Errorf("a server for nobody: %s", msg)
	}
	var address, public protocol.TailcatSecret
	c.must(protocol.MethodTailcatCopy, protocol.TailcatCopyParams{ID: server, What: protocol.TailcatCopyAddress}, &address)

	// A QR code is only for what the user was told.
	for access, code := range map[string]string{
		protocol.TailcatAnyone: protocol.CodeState, "x": protocol.CodeState, protocol.TailcatListed: "", "": "",
	} {
		p := protocol.TailcatCopyParams{ID: server, What: protocol.TailcatCopyAddress, For: access}
		if code != "" {
			c.wantCode(code, protocol.MethodTailcatCopy, p)
			continue
		}
		var got protocol.TailcatSecret
		if c.must(protocol.MethodTailcatCopy, p, &got); got != address {
			t.Errorf("%q: the address is another one", access)
		}
	}
	var command protocol.TailcatSecret
	c.must(protocol.MethodTailcatCopy, protocol.TailcatCopyParams{ID: server, What: protocol.TailcatCopyCommand}, &command)
	if command.Text != "tailcat forward "+address.Text+" "+strconv.Itoa(target) {
		t.Error("the command is wrong")
	}

	client := c.save(protocol.TailcatSettings{Name: "Client", Kind: protocol.TailcatClient, Address: address.Text, Forwards: strconv.Itoa(here) + ":" + strconv.Itoa(target)})
	c.must(protocol.MethodTailcatCopy, protocol.TailcatCopyParams{ID: client, What: protocol.TailcatCopyKey}, &public)
	settings.ID, settings.Allow = server, public.Text
	c.save(settings)
	p := c.plan(server)
	if p.Site != "" || !p.Insecure || len(p.Relays) != 1 || p.Keys != 1 || p.Access != protocol.TailcatListed || !slices.Equal(p.Targets, []string{at(target)}) {
		t.Errorf("the server's plan: %+v", p)
	}
	c.must(protocol.MethodTailcatStart, protocol.TailcatStartParams{ID: server, Token: p.Token}, nil)
	c.untilTunnel("it serves", server, is(protocol.TailcatServing))
	c.wantCode(protocol.CodeState, protocol.MethodTailcatCreate, id)

	c.startTunnel(client) // for the lookup
	c.untilTunnel("the client asks about its relay", client, is(protocol.TailcatAsk))
	c.startTunnel(client)
	c.untilTunnel("the client is connected", client, is(protocol.TailcatConnected))
	eventually(t, "it goes through both", func() bool { return get() == "hello" })
	c.untilTunnel("it is counted", server, func(t protocol.TailcatTunnel) bool { return t.Served > 0 && t.Active == 0 })

	// With another list, the same client gets nothing. It needs a new yes.
	c.wantCode(protocol.CodeState, protocol.MethodTailcatSave, settings)
	c.must(protocol.MethodTailcatStop, id, nil)
	settings.Allow = key.NewNode().Public().String()
	c.save(settings)
	if q := c.plan(server); q.Token == p.Token {
		t.Error("the plan with another client has the same token")
	}
	c.wantCode(protocol.CodeState, protocol.MethodTailcatStart, protocol.TailcatStartParams{ID: server, Token: p.Token})
	c.startTunnel(server)
	c.untilTunnel("it serves again", server, is(protocol.TailcatServing))
	if got := get(); got != "" {
		t.Errorf("a client that is not listed any more: %q", got)
	}

	secrets, _, err := account.ReadTailcatSecrets(filepath.Join(ct.root, "tailcat", server), mustTailcat(t, l, server).Secret)
	if err != nil || secrets.PSK == "" {
		t.Fatalf("CONTROL: the server has no pre-shared key: %v", err)
	}
	fresh := connect(t, ct.root)
	var events json.RawMessage
	c.must(protocol.MethodTailcatLog, id, &events)
	if !strings.Contains(string(events), `"state":"serving"`) {
		t.Errorf("the events: %s", events)
	}
	c.wantCode(protocol.CodeNotFound, protocol.MethodTailcatLog, protocol.TailcatParams{ID: "x"})
	texts := map[string]string{"the snapshot": fresh.raw.String(), "the layer's log": l.log.String(), "the events": string(events)}
	for _, secret := range []string{secrets.Address, secrets.Key, secrets.PSK, settings.Allow} {
		for where, text := range texts {
			if strings.Contains(text, secret) {
				t.Errorf("there is a secret or a key in %s", where)
			}
		}
	}

	// A new address ends the old one, and takes the yes back.
	c.must(protocol.MethodTailcatStop, id, nil)
	c.must(protocol.MethodTailcatCreate, id, nil)
	var next protocol.TailcatSecret
	c.must(protocol.MethodTailcatCopy, protocol.TailcatCopyParams{ID: server, What: protocol.TailcatCopyAddress}, &next)
	files, _ := filepath.Glob(filepath.Join(ct.root, "tailcat", server, "secret-*"))
	if next.Text == "" || next.Text == address.Text || len(files) != 1 {
		t.Errorf("after a new address there are %d secrets", len(files))
	}
}

func mustTailcat(t *testing.T, l *layer, id string) account.Tailcat {
	t.Helper()
	saved, err := l.s.getTailcat(id)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestReadTailcatServer(t *testing.T) {
	one := key.NewNode().Public().String()
	good := protocol.TailcatSettings{Name: "Server", Kind: protocol.TailcatServer, Ports: "8080 22", Access: protocol.TailcatListed, Allow: one}
	got, err := readTailcat(good)
	if err != nil || got.Ports != "22, 8080" || got.Access != cat.Listed || got.Allow != one || len(got.Listens()) != 0 {
		t.Errorf("%+v, %v", got, err)
	}
	for n, f := range []func(p *protocol.TailcatSettings){
		func(p *protocol.TailcatSettings) { p.Allow = "" },
		func(p *protocol.TailcatSettings) { p.Access, p.Allow = protocol.TailcatAnyone, "" },
	} {
		p := good
		f(&p)
		if _, err := readTailcat(p); err != nil {
			t.Errorf("good %d: %v", n, err)
		}
	}
	for n, f := range []func(p *protocol.TailcatSettings){
		func(p *protocol.TailcatSettings) { p.Ports = "" },
		func(p *protocol.TailcatSettings) { p.Ports = "22-25" },
		func(p *protocol.TailcatSettings) { p.Access = "" },
		func(p *protocol.TailcatSettings) { p.Access, p.Allow = "", "" },
		func(p *protocol.TailcatSettings) { p.Access, p.Allow = "everybody", "" },
		func(p *protocol.TailcatSettings) { p.Access = protocol.TailcatAnyone },
		func(p *protocol.TailcatSettings) { p.Allow = "nodekey:x" },
		func(p *protocol.TailcatSettings) { p.Address = "tcx" },
		func(p *protocol.TailcatSettings) { p.Forwards = "80" },
		func(p *protocol.TailcatSettings) { p.Socks = 1080 },
		func(p *protocol.TailcatSettings) { p.Kind = protocol.TailcatClient },
	} {
		p := good
		f(&p)
		if got, err := readTailcat(p); err == nil {
			t.Errorf("wrong %d: %+v", n, got)
		}
	}
}

// Nothing starts beside TUN, and nothing if that is not known.
func TestTailcatBesideTUN(t *testing.T) {
	answers := func(s tunservice.Status) *fakeTUN {
		return &fakeTUN{user: "1000", answer: func(tunservice.Request) string { return says(tunservice.Response{Status: &s}) }}
	}
	off := tunservice.Status{State: tunservice.StateStopped, OnFailure: "block", Block: tunservice.BlockOff}
	change := func(f func(s *tunservice.Status)) tunservice.Status {
		s := off
		f(&s)
		return s
	}
	for name, tt := range map[string]struct {
		host TUNHost
		ok   bool
	}{
		"absent":       {noTUN(), true},
		"off":          {answers(off), true},
		"on":           {answers(*working()), false},
		"wanted":       {answers(change(func(s *tunservice.Status) { s.Enabled = true })), false},
		"starting":     {answers(change(func(s *tunservice.Status) { s.State = tunservice.StateStarting })), false},
		"a new state":  {answers(change(func(s *tunservice.Status) { s.State = "new" })), false},
		"its block":    {answers(change(func(s *tunservice.Status) { s.Block = tunservice.BlockOn })), false},
		"which block":  {answers(change(func(s *tunservice.Status) { s.Block = tunservice.BlockUnknown })), false},
		"no status":    {answers(tunservice.Status{}), false},
		"no answer":    {&fakeTUN{answer: func(tunservice.Request) string { return "" }}, false},
		"not possible": {&fakeTUN{dialErr: errors.New("connection refused")}, false},
	} {
		for _, preview := range []bool{false, true} {
			s := &Server{opt: Options{TUN: tt.host}}
			if preview {
				s.tun = newTUN(tt.host, []string{tunGate + "=1"})
			}
			err := s.tailcatTUN(t.Context())
			if (err == nil) != tt.ok {
				t.Errorf("%s, preview %v: %v", name, preview, err)
			}
			if f, ok := tt.host.(*fakeTUN); ok && slices.ContainsFunc(f.methods(), func(m string) bool { return m != tunservice.MethodStatus }) {
				t.Errorf("%s: it asked for %q", name, f.methods())
			}
		}
	}
}

// The accounts and the tunnels never get each other's ports.
func TestTailcatPorts(t *testing.T) {
	root := t.TempDir()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	l := &layer{done: make(chan error, 1), log: new(logBuf)}
	if l.s, err = New(Options{Root: root, Tailscaled: program, Logf: l.log.logf, TUN: noTUN()}); err != nil {
		t.Fatal(err)
	}
	go func() { l.done <- l.s.Serve() }()
	t.Cleanup(func() { l.close(t) })
	c := connect(t, root)
	if c.snap.Tailcat == nil || !strings.Contains(c.snap.Tailcat.Problem, "tailsocks-cat") {
		t.Errorf("that the program is missing is not said: %+v", c.snap.Tailcat)
	}
	a := c.add("Home", "")
	_, socksPort, _ := net.SplitHostPort(a.SocksAddr)
	proxyPort, _ := strconv.Atoi(socksPort)
	_, text, _ := net.SplitHostPort(a.HTTPAddr)
	httpPort, _ := strconv.Atoi(text)
	tunnelPort, open := localPort(t), localPort(t)
	strict := true
	text = strconv.Itoa(open)
	c.must(protocol.MethodAccountSettings, protocol.SettingsParams{ID: a.ID, Strict: &strict, OpenPorts: &text}, nil)

	old := account.Tailcat{ID: account.NewID(), Name: "Old", Kind: cat.Client, Forwards: strconv.Itoa(tunnelPort)}
	tunnel, err := supervisor.NewTailcat(l.s.tailcat.cfg, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	l.s.mu.Lock()
	err = l.s.putTailcat(old)
	l.s.tailcat.tunnels[old.ID] = tunnel
	l.s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	byeDPI := localPort(t)
	if err := l.s.recordByeDPI(a.ID, account.Options{ByeDPIPort: byeDPI}); err != nil {
		t.Fatal(err)
	}
	for port, want := range map[int]string{proxyPort: "Home", httpPort: "Home", byeDPI: "ByeDPI", tunnelPort: "Old", open: "opens port"} {
		for _, n := range []account.Tailcat{{Forwards: strconv.Itoa(port) + ":1"}, {Socks: port}} {
			n.ID = account.NewID()
			if err := l.s.checkTailcat(n); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("port %d: %v, want %q", port, err, want)
			}
		}
	}
	if err := l.s.checkTailcat(old); err != nil {
		t.Errorf("its own port: %v", err)
	}
	// A server leads to no proxy and no tunnel of ours, and none of them
	// gets one of its ports later. Another program's port is fine, also if
	// the account opens it.
	server := account.Tailcat{ID: account.NewID(), Name: "Out", Kind: cat.Server}
	for port, want := range map[int]string{proxyPort: "Home", httpPort: "Home", byeDPI: "ByeDPI", tunnelPort: "Old", open: ""} {
		server.Ports = strconv.Itoa(port)
		err := l.s.checkTailcat(server)
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("a server for port %d: %v, want %q", port, err, want)
		}
	}
	server.Ports = strconv.Itoa(open)
	l.s.mu.Lock()
	err = l.s.putTailcat(server)
	// The view needs one. Nothing starts it.
	l.s.tailcat.tunnels[server.ID], _ = supervisor.NewTailcat(l.s.tailcat.cfg, server.ID)
	l.s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if msg := c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountPorts, protocol.PortsParams{ID: a.ID, HTTP: &open}); !strings.Contains(msg, "Out") {
		t.Errorf("the account's port: %s", msg)
	}
	if err := l.s.checkTailcat(account.Tailcat{ID: account.NewID(), Socks: open}); err == nil {
		t.Error("a tunnel may listen where a server leads")
	}
	testTailcatAndByeDPI(t, l, c, program, tunnelPort, open)
	if slices.Contains(l.s.tailcat.listens(), open) {
		t.Error("another program's port is closed to the tailnets")
	}
	c.must(protocol.MethodAccountSettings, protocol.SettingsParams{ID: a.ID, OpenPorts: &text}, nil)
	msg := c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountPorts, protocol.PortsParams{ID: a.ID, HTTP: &tunnelPort})
	if !strings.Contains(msg, "Old") {
		t.Errorf("the account's port: %s", msg)
	}
	text = strconv.Itoa(tunnelPort)
	if msg := c.wantCode(protocol.CodeBadRequest, protocol.MethodAccountSettings, protocol.SettingsParams{ID: a.ID, OpenPorts: &text}); !strings.Contains(msg, "Old") {
		t.Errorf("the account's open port: %s", msg)
	}
	text = "udp:" + text
	c.must(protocol.MethodAccountSettings, protocol.SettingsParams{ID: a.ID, OpenPorts: &text}, nil)
}

// testTailcatAndByeDPI is for another account, whose ByeDPI is off at first.
func testTailcatAndByeDPI(t *testing.T, l *layer, c *conn, program string, tunnelPort, target int) {
	t.Helper()
	b := c.add("Other", "")
	// A tunnel got the port after it was chosen.
	for port, name := range map[int]string{tunnelPort: "Old", target: "Out"} {
		if err := l.s.recordByeDPI(b.ID, account.Options{ByeDPIPort: port}); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("ByeDPI at port %d of %q: %v", port, name, err)
		}
	}
	// It is never chosen either. If tunnels have every port, none is left.
	yes, real := true, l.s.tailcat.ports.Load()
	turnOn := protocol.ByeDPIParams{ID: b.ID, On: &yes, Program: &program}
	all, names := []int{}, map[int]string{}
	for port := range 1 << 16 {
		all = append(all, port)
		names[port] = "Every"
	}
	for _, p := range []*tailcatPorts{{listens: all, names: names}, {targets: all, names: names}} {
		l.s.tailcat.ports.Store(p)
		if err := l.s.setByeDPI(t.Context(), turnOn); err == nil || !strings.Contains(err.Error(), "no free port") {
			t.Errorf("ByeDPI was given a port of a tunnel: %v", err)
		}
	}
	l.s.tailcat.ports.Store(real)
	c.must(protocol.MethodAccountByeDPI, turnOn, nil) // CONTROL

	// Each account's policy closes the ports of both, also in strict mode.
	// No account was ever started here, so the folders are missing.
	accounts := l.s.accounts()
	for _, a := range accounts {
		if err := os.MkdirAll(l.s.cfg.Dir(a.ID), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.s.cfg.UpdateReach(); err != nil {
		t.Fatal(err)
	}
	for _, of := range accounts {
		policies, _ := filepath.Glob(filepath.Join(l.s.cfg.Dir(of.ID), "tailnet-reach"))
		if len(policies) != 1 {
			t.Fatalf("the policy of %s: %v", of.Name, policies)
		}
		policy, err := os.ReadFile(policies[0])
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range accounts {
			if a.Options.ByeDPIPort == 0 {
				t.Fatalf("%s has no ByeDPI", a.Name)
			}
			for _, port := range append(a.AllPorts(), tunnelPort) {
				if !strings.Contains(string(policy), fmt.Sprintf("close tcp %d\n", port)) {
					t.Errorf("the policy of %s leaves port %d of %s or of the tunnel open:\n%s", of.Name, port, a.Name, policy)
				}
			}
		}
	}

	// A port that ByeDPI had a moment ago may still be in use.
	no, old := false, accounts[slices.IndexFunc(accounts, func(a account.Account) bool { return a.ID == b.ID })].Options.ByeDPIPort
	c.must(protocol.MethodAccountByeDPI, protocol.ByeDPIParams{ID: b.ID, On: &no}, nil)
	for _, n := range []account.Tailcat{{Socks: old}, {Kind: cat.Server, Ports: strconv.Itoa(old)}} {
		n.ID = account.NewID()
		if err := l.s.checkTailcat(n); err == nil || !strings.Contains(err.Error(), "an old proxy") {
			t.Errorf("the old port %d of ByeDPI: %v", old, err)
		}
	}
}

func TestReadTailcat(t *testing.T) {
	good := protocol.TailcatSettings{Name: " Server ", Kind: protocol.TailcatClient, Forwards: "8080 81:80", Socks: 1080}
	got, err := readTailcat(good)
	if err != nil || got.Name != "Server" || got.Forwards != "8080, 81:80" || got.Socks != 1080 || got.Enabled {
		t.Errorf("%+v, %v", got, err)
	}
	for n, f := range []func(p *protocol.TailcatSettings){
		func(p *protocol.TailcatSettings) { p.Name = " " },
		func(p *protocol.TailcatSettings) { p.Name = strings.Repeat("ж", maxTailcatName+1) },
		func(p *protocol.TailcatSettings) { p.Kind = "" },
		func(p *protocol.TailcatSettings) { p.Kind = "other" },
		func(p *protocol.TailcatSettings) { p.Forwards = "0" },
		func(p *protocol.TailcatSettings) { p.Forwards, p.Socks = "", 0 },
		func(p *protocol.TailcatSettings) { p.Socks = 8080 },
		func(p *protocol.TailcatSettings) { p.Socks = -1 },
		func(p *protocol.TailcatSettings) { p.Socks = 65536 },
	} {
		p := good
		f(&p)
		if got, err := readTailcat(p); err == nil {
			t.Errorf("wrong %d: %+v", n, got)
		}
	}
}

// What changes the question for a running tunnel, and what does not.
func TestKillSwitches(t *testing.T) {
	a := account.Account{ID: "0123456789ab", Name: "Home"}
	a.Options.KillSwitch = true
	now := killSwitches([]account.Account{a})
	same := a
	same.Name, same.SocksPort, same.Options.TaildropWatch = "Other", 1, true
	if killSwitches([]account.Account{same, {ID: "ba9876543210"}}) != now {
		t.Error("something else asks again")
	}
	for n, f := range []func(o *account.Options){
		func(o *account.Options) { o.KillSwitch = false },
		func(o *account.Options) { o.KillSwitchDNS = true },
		func(o *account.Options) { o.KillSwitchCGNAT = true },
		func(o *account.Options) { o.KillSwitchSearch = true },
		func(o *account.Options) { o.KillSwitchAllow = "198.18.0.0/24" },
	} {
		b := a
		f(&b.Options)
		if killSwitches([]account.Account{b}) == now {
			t.Errorf("change %d is not seen", n)
		}
	}
}
