package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

var errMadeUp = errors.New("a made-up reason")

func codes(all []protocol.Check) (c []string) {
	for _, f := range all {
		c = append(c, f.Code)
	}
	return c
}

func wantCode(t *testing.T, what string, got protocol.Check, want string) {
	t.Helper()
	if got.Code != want {
		t.Errorf("%s: %q, want %q", what, got.Code, want)
	}
	if f, ok := findings[got.Code]; !ok || strings.ContainsAny(got.Text+got.Advice, "{}") {
		t.Errorf("%s: %q is not known or not filled in (%v): %+v", what, got.Code, f, got)
	}
}

func TestHangingCheck(t *testing.T) {
	var r Runner
	var started atomic.Int32
	release := make(chan struct{})
	checks := []check{
		{"first", func(context.Context) []protocol.Check { return one(found("first", "write-ok", nil)) }},
		{"hangs", func(context.Context) []protocol.Check {
			started.Add(1)
			<-release // whatever its context says
			return one(found("hangs", "space-low", nil))
		}},
		{"panics", func(context.Context) []protocol.Check { panic("a made-up bug") }},
		{"last", func(context.Context) []protocol.Check { return one(found("last", "rights-ok", nil)) }},
	}
	for range 2 { // the second time it still hangs and must not start again
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		began := time.Now()
		all := r.run(ctx, checks)
		cancel()
		if want := []string{"write-ok", "check-not-finished", "check-failed", "rights-ok"}; !slices.Equal(codes(all), want) {
			t.Fatalf("got %q, want %q", codes(all), want)
		}
		if all[1].State != protocol.CheckUnknown || all[2].State != protocol.CheckUnknown || all[2].Name != "panics" {
			t.Errorf("got %+v", all)
		}
		if d := time.Since(began); d > 5*time.Second {
			t.Errorf("it took %v", d)
		}
	}
	if n := started.Load(); n != 1 {
		t.Errorf("the check that hangs was started %d times", n)
	}
	close(release)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if all := r.run(ctx, checks); all[1].Code != "space-low" {
		t.Errorf("once it has ended: %q", codes(all))
	}
}

func TestVersions(t *testing.T) {
	for _, tt := range [][3]string{
		{"0.1.0", "0.1.0", "layer-ok"}, {"dev", "dev", "layer-ok"},
		{"0.1.0", "0.2.0", "layer-old"}, {"0.9.0", "0.10.0", "layer-old"}, {"0.1.0-beta", "0.1.1", "layer-old"},
		{"1.0.0", "0.9.9", "layer-new"},
		{"dev", "0.1.0", "layer-unknown"}, {"0.1.0", "", "layer-unknown"}, {"", "", "layer-unknown"},
		{"0.1.0-beta", "0.1.0", "layer-unknown"}, {"0.1", "0.1.0", "layer-unknown"},
	} {
		wantCode(t, fmt.Sprint(tt), layer(tt[0], tt[1]), tt[2])
	}
	for _, tt := range [][2]string{
		{"1.2.3\n  long version: 1.2.3-tailsocks\n", "tailscaled-ok"},
		{"1.2.3\r\n  long version: 1.2.3-tailsocks\r\n", "tailscaled-ok"},
		{"1.2.2\n  long version: 1.2.2-tailsocks\n", "tailscaled-version"},
		{"1.2.3\n  long version: 1.2.3-t0123\n", "tailscaled-other"},
		{"", "tailscaled-unknown"}, {"1.2.3\n", "tailscaled-unknown"},
	} {
		wantCode(t, tt[0], programVersion(tt[0], "1.2.3"), tt[1])
	}
	wantCode(t, "no program", program(t.Context(), filepath.Join(t.TempDir(), "none"), "1"), "tailscaled-missing")
	for v, want := range map[string]string{
		"1.2.3-tailsocks": "daemon-ok", "1.2.2-tailsocks": "daemon-version", "1.2.3": "daemon-other", "": "daemon-other",
	} {
		wantCode(t, v, daemonVersion(v, nil, "1.2.3"), want)
	}
	wantCode(t, "no answer", daemonVersion("", errMadeUp, "1.2.3"), "daemon-unknown")
}

func TestPortUse(t *testing.T) {
	list := []listener{
		// Other addresses are not in the way.
		{netip.MustParseAddr("192.168.1.5"), 1000, 5, "other"},
		{netip.MustParseAddr("::1"), 1000, 5, "other"},
		{netip.MustParseAddr("127.0.0.1"), 1055, 42, "tailscaled"},
		{netip.MustParseAddr("0.0.0.0"), 1056, 7, "other"},
		{port: 1057},
		{port: 1058, process: "named"},
		{port: 1059}, {port: 1059, pid: 7, process: "other"}, {port: 1059, pid: 42},
		{netip.MustParseAddr("::"), 1060, 8, ""},
		{port: 1061}, {port: 1061, pid: 7, process: "other"},
	}
	for _, tt := range []struct {
		port   string
		daemon int
		err    error
		want   string
	}{
		{"1000", 0, nil, "port-free"},
		{"1000", 42, nil, "port-missing"},
		{"1000", 0, errMadeUp, "port-account-unknown"},
		{"1055", 42, nil, "port-ours"},
		{"1055", 0, nil, "port-busy"},
		{"1055", 0, errMadeUp, "port-account-unknown"},
		{"1056", 42, nil, "port-busy"},
		{"1057", 42, nil, "port-user-unknown"},
		{"1057", 0, nil, "port-busy-unknown"},
		{"1058", 42, nil, "port-user-unknown"},
		{"1058", 0, nil, "port-busy"},
		{"1059", 42, nil, "port-ours"},
		{"1060", 0, nil, "port-busy"},
		{"1061", 0, nil, "port-busy"},
		{"1061", 42, nil, "port-busy"},
	} {
		if want := map[string]string{"port-free": "port-others-unknown"}[tt.want]; want != "" {
			wantCode(t, "incomplete", portUse(tt.port, list, false, tt.daemon, tt.err), want)
		} else {
			wantCode(t, "incomplete", portUse(tt.port, list, false, tt.daemon, tt.err), tt.want)
		}
		got := portUse(tt.port, list, true, tt.daemon, tt.err)
		wantCode(t, fmt.Sprintf("%+v", tt), got, tt.want)
		if tt.want == "port-busy" && (tt.port == "1056" || tt.port == "1061") && got.Args["process"] != "other (PID 7)" {
			t.Errorf("the name of the process: %+v", got)
		}
	}
}

func TestParseNetstat(t *testing.T) {
	got, err := parseNetstat(`Active Internet connections (including servers)
Proto Recv-Q Send-Q  Local Address          Foreign Address        (state)
tcp4       0      0  127.0.0.1.1055         *.*                    LISTEN
tcp4       0      0  192.0.2.1.5000         198.51.100.1.443       ESTABLISHED
tcp4       0      0  192.0.2.1.5001         198.51.100.1.443
tcp46      0      0  *.80                   *.*                    LISTEN
tcp6       0      0  ::1.1056               *.*                    LISTEN
tcp6       0      0  fe80::aaaa:bbbb:.1057  *.*                    LISTEN
`)
	want := []listener{
		{addr: netip.MustParseAddr("127.0.0.1"), port: 1055}, {port: 80},
		{addr: netip.MustParseAddr("::1"), port: 1056}, {port: 1057},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %+v, %v, want %+v", got, err, want)
	}
	const head = "Proto Recv-Q\n"
	for _, bad := range []string{"", "x\n", head + "x\n", head + "tcp4 0 0 nothing *.* LISTEN\n", head + "tcp4 0\n"} {
		if got, err := parseNetstat(bad); err == nil {
			t.Errorf("%q has no error: %+v", bad, got)
		}
	}
}

func TestParseLsof(t *testing.T) {
	got := parseLsof("p42\ncone two\nf5\nn127.0.0.1:1055\nf6\nn[::1]:1055\nf7\nn*:80\np43\ncother\nn*:80\nn*:*\n\n")
	want := []listener{
		{netip.MustParseAddr("127.0.0.1"), 1055, 42, "one two"}, {netip.MustParseAddr("::1"), 1055, 42, "one two"},
		{port: 80, pid: 42, process: "one two"}, {port: 80, pid: 43, process: "other"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseProcNet(t *testing.T) {
	const head = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"
	const rest = " 00000000:00000000 00:00000000 00000000  1000        0 "
	got, inodes, err := parseProcNet(head +
		"   0: 0100007F:041F 00000000:0000 0A" + rest + "12345 1 0000000000000000 100 0 0 10 0\n" +
		"   1: 0100007F:0420 00000000:0000 01" + rest + "12346 1\n" +
		"   2: 00000000000000000000000001000000:0421 00000000000000000000000000000000:0000 0A" + rest + "12347 1\n" +
		"   3: 0000000000000000FFFF00000100007F:0422 00000000000000000000000000000000:0000 0A" + rest + "12348 1\n")
	want := []listener{
		{addr: netip.MustParseAddr("127.0.0.1"), port: 1055},
		{addr: netip.MustParseAddr("::1"), port: 1057},
		{addr: netip.MustParseAddr("::ffff:127.0.0.1"), port: 1058},
	}
	if err != nil || !slices.Equal(got, want) || !slices.Equal(inodes, []string{"12345", "12347", "12348"}) {
		t.Errorf("got %+v, %q, %v, want %+v", got, inodes, err, want)
	}
	if !got[0].blocks() || got[1].blocks() || !got[2].blocks() {
		t.Error("the wrong ones are in the way of 127.0.0.1")
	}
	for _, bad := range []string{"", "x\n", head + "x\n", head + "0: 01:041F 0:0 0A" + rest + "1\n", head + "0: 0100007F:x 0:0 0A" + rest + "1\n"} {
		if got, _, err := parseProcNet(bad); err == nil {
			t.Errorf("%q has no error: %+v", bad, got)
		}
	}
}

func TestOtherClients(t *testing.T) {
	ours := map[int]bool{0: true, 10: true}
	for _, tt := range []struct {
		what      string
		processes []process
		err       error
		ourErr    error
		files     []string
		filesErr  error
		want      []string
	}{
		{what: "none", processes: []process{{1, "init"}, {10, "tailscaled"}, {11, "tailsocksd"}, {12, "tailscale-something"}}, want: []string{"tailscale-none"}},
		{what: "daemon", processes: []process{{20, "tailscaled.exe"}}, files: []string{"x"}, want: []string{"tailscale-running"}},
		{what: "app", processes: []process{{20, "Tailscale"}}, want: []string{"tailscale-running"}},
		{what: "extension", processes: []process{{20, "io.tailscale.ipn"}}, err: errMadeUp, want: []string{"tailscale-running"}},
		{what: "Windows", processes: []process{{20, "Tailscale-IPN.exe"}}, want: []string{"tailscale-running"}},
		{what: "only installed", files: []string{"/Applications/Tailscale.app"}, want: []string{"tailscale-installed"}},
		{what: "no list", err: errMadeUp, want: []string{"tailscale-unknown"}},
		{what: "a part of the list", err: errMadeUp, files: []string{"x"}, processes: []process{{1, "x"}}, want: []string{"tailscale-unknown"}},
		{what: "no files", filesErr: errMadeUp, want: []string{"tailscale-unknown"}},
		{what: "maybe ours", processes: []process{{20, "tailscaled"}}, ourErr: errMadeUp, want: []string{"tailscale-unclear"}},
		{what: "NetBird", processes: []process{{20, "netbird"}, {21, "NetBird-UI.exe"}}, want: []string{"tailscale-none", "netbird-running"}},
	} {
		got := otherClients(tt.processes, tt.err, ours, tt.ourErr, tt.files, tt.filesErr)
		if !slices.Equal(codes(got), tt.want) {
			t.Errorf("%s: %q, want %q", tt.what, codes(got), tt.want)
		}
	}
}

// Without an answer nothing may be ok.
func TestUnknown(t *testing.T) {
	none := filepath.Join(t.TempDir(), "none")
	wantCode(t, "rights", rights(none), "rights-unknown")
	wantCode(t, "write", writable(none), "write-unknown")
	wantCode(t, "space", space(freeSpace(none)), "space-unknown")
	if runtime.GOOS != "windows" { // there it only depends on the disk
		wantCode(t, "place", place(none), "place-unknown")
	}
	wantCode(t, "space", space(minSpace, nil), "space-ok")
	wantCode(t, "space", space(minSpace-1, nil), "space-low")
}

func TestCloud(t *testing.T) {
	for path, want := range map[string]string{
		"/Users/a/Library/Application Support/TailSocks":                  "",
		"/Users/a/Library/Mobile Documents/com~apple~CloudDocs/TailSocks": "iCloud Drive",
		"/Users/a/Library/CloudStorage/OneDrive-Personal/x":               "OneDrive",
		"C:/Users/a/OneDrive - Company/TailSocks":                         "OneDrive",
		"C:/Users/a/OneDrive":                                             "OneDrive",
		"C:/Users/a/iCloudDrive/x":                                        "iCloud Drive",
		"C:/Users/a/not-OneDrive/x":                                       "",
	} {
		if got := cloud(path); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
}

func TestClock(t *testing.T) {
	a := func(text string) []Account {
		return []Account{{Account: protocol.Account{ID: "a1", Health: []protocol.Health{{Text: text}}}}}
	}
	for _, text := range []string{
		"x509: certificate has expired or is not yet valid: current time 2001-01-01T00:00:00Z is before 2026-01-01T00:00:00Z",
		"cert not yet valid until 2026-01-01; is your clock correct?",
	} {
		if got := clock(a(text)); len(got) != 1 || got[0].Code != "clock-maybe-wrong" || got[0].Account != "a1" {
			t.Errorf("%q: %+v", text, got)
		}
	}
	if got := clock(a("something else")); len(got) != 0 {
		t.Errorf("without a warning: %+v", got)
	}
}

// newRoot is a data folder like the real one.
func newRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "root")
	for _, err := range []error{
		os.MkdirAll(filepath.Join(root, "accounts", "a1", "state"), 0o700),
		os.WriteFile(filepath.Join(root, "accounts.json"), []byte("{}"), 0o600),
		os.WriteFile(filepath.Join(root, "accounts", "a1", "state", "open"), nil, 0o644),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRights(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("NOT CHECKED: other access lists on Windows")
	}
	root := newRoot(t)
	// A readable file in a private folder is fine.
	wantCode(t, "private", rights(root), "rights-ok")
	wantCode(t, "private", writable(root), "write-ok")

	if err := os.Chmod(root, 0o750); err != nil {
		t.Fatal(err)
	}
	if got := rights(root); got.Code != "rights-open" || got.Args["path"] != root {
		t.Errorf("an open folder with private ones in it: %+v", got)
	}
	if err := os.Chmod(filepath.Join(root, "accounts.json"), 0o604); err != nil {
		t.Fatal(err)
	}
	if got := rights(root); got.Code != "rights-open" || !strings.Contains(got.Args["path"], "accounts.json") {
		t.Errorf("an open file: %+v", got)
	}

	if os.Getuid() == 0 {
		t.Skip("NOT CHECKED: this user may write everywhere")
	}
	if err := os.Chmod(filepath.Join(root, "accounts"), 0o500); err != nil {
		t.Fatal(err)
	}
	wantCode(t, "read-only", writable(root), "write-no")
	if err := os.Chmod(filepath.Join(root, "accounts"), 0o700); err != nil { // for the cleanup
		t.Fatal(err)
	}
}

// tree is everything in a folder, with times.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Not d.Info: on Windows a folder's listing can have old times.
		fi, err := os.Lstat(path)
		if err == nil {
			all[path] = fmt.Sprint(fi.Mode(), fi.Size(), fi.ModTime())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// All checks on this computer. They end in time and change nothing. What else
// they find depends on the computer.
func TestRun(t *testing.T) {
	root := newRoot(t)
	before := tree(t, root)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	account := func(id string, pid int) Account {
		return Account{
			Account: protocol.Account{ID: id, SocksAddr: "127.0.0.1:" + port, HTTPAddr: "127.0.0.1:1", Process: protocol.ProcessRunning},
			Daemon:  func() (proc.ID, error) { return proc.ID{PID: pid}, nil },
			Version: func(context.Context) (string, error) { return "", errMadeUp },
		}
	}
	var r Runner
	began := time.Now()
	all := r.Run(t.Context(), Input{
		Root: root, Tailscaled: filepath.Join(root, "none"), LayerVersion: "1", ClientVersion: "2",
		// For the second one this test is somebody else.
		Accounts: []Account{account("a1", os.Getpid()), account("a2", 0)},
	})
	if d := time.Since(began); d > timeout+5*time.Second {
		t.Errorf("it took %v", d)
	}
	if after := tree(t, root); !maps.Equal(before, after) {
		t.Errorf("the checks have changed the data folder:\n%v\n%v", before, after)
	}
	names := map[string]bool{}
	for _, c := range all {
		t.Logf("%-10s %-8s %-3s %s", c.Name, c.State, c.Account, c.Text)
		wantCode(t, c.Name, c, c.Code)
		names[c.Name] = true
		if c.Name == "ports" && strings.Contains(c.Args["port"], port) {
			want := map[string]string{"a1": "port-ours", "a2": "port-busy"}[c.Account]
			wantCode(t, "the port of "+c.Account, c, want)
		}
	}
	for _, name := range []string{"layer", "tailscaled", "daemon", "rights", "write", "space", "place", "ports", "tailscale"} {
		if !names[name] {
			t.Errorf("there is no answer about %q", name)
		}
	}
	for _, code := range []string{"layer-old", "tailscaled-missing", "daemon-unknown", "write-ok", "space-ok"} {
		if !slices.Contains(codes(all), code) {
			t.Errorf("%q is missing", code)
		}
	}
	list, err := processes()
	if err != nil || !slices.ContainsFunc(list, func(p process) bool { return p.pid == os.Getpid() && p.name != "" }) {
		t.Errorf("this process is not in the list of %d processes: %v", len(list), err)
	}
}

// The app has each text in both languages, with the same arguments.
func TestTranslations(t *testing.T) {
	arg := regexp.MustCompile(`\{\s*\$?([a-z]+)\s*\}`)
	argsOf := func(s string) (all []string) {
		for _, m := range arg.FindAllStringSubmatch(s, -1) {
			all = append(all, m[1])
		}
		slices.Sort(all)
		return slices.Compact(all)
	}
	for _, lang := range []string{"en", "ru"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "i18n", lang, "diagnostics.ftl"))
		if err != nil {
			t.Fatal(err)
		}
		messages := map[string]string{}
		for line := range strings.Lines(string(b)) {
			if id, text, ok := strings.Cut(line, " = "); ok && strings.HasPrefix(id, "diag-check-") {
				messages[strings.TrimPrefix(id, "diag-check-")] = strings.TrimSpace(text)
			}
		}
		for code, f := range findings {
			for id, text := range map[string]string{code: f.text, code + "-advice": f.advice} {
				got, ok := messages[id]
				delete(messages, id)
				if ok != (text != "") {
					t.Errorf("%s: diag-check-%s is there: %v", lang, id, ok)
				} else if !slices.Equal(argsOf(got), argsOf(text)) {
					t.Errorf("%s: diag-check-%s has %v, want %v", lang, id, argsOf(got), argsOf(text))
				} else if lang == "en" && strings.ReplaceAll(got, "{ $", "{") != strings.ReplaceAll(text, "}", " }") {
					t.Errorf("en: diag-check-%s is %q, want %q", id, got, text)
				}
			}
		}
		for id := range messages {
			t.Errorf("%s: diag-check-%s belongs to no finding", lang, id)
		}
	}
}
