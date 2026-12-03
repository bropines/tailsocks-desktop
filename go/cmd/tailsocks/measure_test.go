package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/layertest"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/tailcfg"
)

// cpu is how much CPU time a process has used.
func cpu(t *testing.T, pid int) time.Duration {
	t.Helper()
	out, err := exec.Command("ps", "-o", "time=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		t.Fatal(err)
	}
	var total float64
	for _, part := range strings.Split(strings.TrimSpace(string(out)), ":") {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil {
			t.Fatal(err)
		}
		total = 60*total + n
	}
	return time.Duration(total * float64(time.Second))
}

// TestMeasureTraffic says what a large network costs:
//
//	TAILSOCKS_MEASURE=1 go test -run TestMeasureTraffic -v ./cmd/tailsocks
//
// Other programs change the times, but hardly the CPU times.
func TestMeasureTraffic(t *testing.T) {
	if os.Getenv("TAILSOCKS_MEASURE") == "" || runtime.GOOS != "darwin" {
		t.Skip("a measurement; only macOS's ps has parts of a second")
	}
	const devices = 2000
	ctl, url := layertest.Control(t)
	for range devices {
		ctl.AddFakeNode()
	}
	for n, node := range ctl.AllNodes() {
		node.Name = fmt.Sprintf("device-%04d.example.ts.net.", n)
		node.Hostinfo = (&tailcfg.Hostinfo{OS: "linux"}).View()
		node.Online = new(n%2 == 0)
		node.Tags = []string{"tag:server"}
		node.KeyExpiry = time.Now().Add(1000 * time.Hour)
		ctl.UpdateNode(node)
	}
	c := newCLI(t)
	id := c.add("big", url)
	c.ok([]string{"start", id})
	c.ok([]string{"login", id}, "connected")
	waitPeers(t, c, id, devices)
	acc := c.account(id)
	b, err := json.Marshal(acc)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("a snapshot has %d bytes", len(b))

	root := must(filepath.EvalSymlinks(c.o.Root))
	path := must(ipc.Path(root, "layer"))
	out, err := exec.Command("pgrep", "-f", "tailsocksd --root "+c.o.Root).Output()
	if err != nil {
		t.Fatal(err)
	}
	layer, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("not one layer: %s", out)
	}
	// Like each call of the app.
	call := func(brief bool, method string) (size int, took time.Duration) {
		began := time.Now()
		if err := exec.Command(c.o.Program, "--root", c.o.Root, "--print-socket").Run(); err != nil {
			t.Fatal(err)
		}
		conn, err := ipc.Dial(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		in := bufio.NewScanner(conn)
		in.Buffer(nil, protocol.MaxMessage)
		send := func(n uint64, method string, params any) int {
			line, _ := json.Marshal(protocol.Request{ID: n, Method: method, Params: must(json.Marshal(params))})
			conn.Write(append(line, '\n'))
			if !in.Scan() || strings.Contains(in.Text(), `"error":`) {
				t.Fatalf("%s: %v, %.200s", method, in.Err(), in.Text())
			}
			return len(in.Bytes())
		}
		size = send(1, protocol.MethodHello, protocol.HelloParams{Protocol: protocol.Version, Client: "measure", Brief: brief})
		if method != "" {
			size += send(2, method, protocol.AccountParams{ID: id})
		}
		return size, time.Since(began)
	}

	time.Sleep(10 * time.Second) // until the beginning is over
	const period = 30 * time.Second
	measure := func(what string, every time.Duration, work func()) {
		l, d, began, n := cpu(t, layer), cpu(t, acc.PID), time.Now(), 0
		for time.Since(began) < period {
			if every > 0 {
				work()
				n++
				time.Sleep(every)
			} else {
				time.Sleep(period)
			}
		}
		l, d = cpu(t, layer)-l, cpu(t, acc.PID)-d
		t.Logf("%s: %d calls in %v, CPU time of the layer %v (%.2f%%), of tailscaled %v (%.2f%%)", what, n,
			time.Since(began).Round(time.Second), l, 100*l.Seconds()/period.Seconds(), d, 100*d.Seconds()/period.Seconds())
	}
	measure("idle", 0, nil)
	var size int
	var took time.Duration
	measure("the page is visible", 5*time.Second, func() { size, took = call(true, protocol.MethodAccountTraffic) })
	t.Logf("one call has %d bytes and takes %v", size, took)
	for _, brief := range []bool{false, true} {
		measure(fmt.Sprintf("only the connection, brief %v", brief), 500*time.Millisecond, func() { size, took = call(brief, "") })
		t.Logf("one connection has %d bytes and takes %v", size, took)
	}
}
