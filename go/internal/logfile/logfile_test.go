package logfile

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/integ"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/redact"
)

var hide = redact.New(nil)

// TestMain is also a process that has its log open all the time, like a
// tailscaled. For each line of its input it writes one to its stderr.
func TestMain(m *testing.M) {
	if os.Getenv("LOGFILE_TEST_WRITER") != "" {
		in := bufio.NewScanner(os.Stdin)
		for in.Scan() {
			fmt.Fprintln(os.Stderr, in.Text())
			fmt.Println("written")
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func write(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = f.WriteString(text)
		f.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string, p protocol.LogsParams) protocol.LogsResult {
	t.Helper()
	r, err := Read(path, p, hide)
	if err != nil {
		t.Fatal(err)
	}
	if r.Lines == nil {
		t.Error("the lines are null")
	}
	return r
}

func texts(lines []protocol.LogLine) (all []string) {
	for _, l := range lines {
		all = append(all, l.Text)
	}
	return all
}

// forward reads everything from a place on, and returns the new place.
func forward(t *testing.T, path string, from protocol.LogPos) (all []string, end protocol.LogPos) {
	t.Helper()
	for range 1000 {
		r := read(t, path, protocol.LogsParams{After: &from})
		if r.Gap {
			t.Fatalf("there is a gap after %+v", from)
		}
		all = append(all, texts(r.Lines)...)
		from = r.End
		if !r.More {
			return all, from
		}
	}
	t.Fatal("reading forward does not end")
	return nil, from
}

// backward reads everything from the newest part on.
func backward(t *testing.T, path string) (all []string) {
	t.Helper()
	p := protocol.LogsParams{}
	for range 1000 {
		r := read(t, path, p)
		if r.Gap {
			t.Fatalf("there is a gap before %+v", p.Before)
		}
		all = append(texts(r.Lines), all...)
		p.Before = &r.Start
		if !r.More {
			return all
		}
	}
	t.Fatal("reading backward does not end")
	return nil
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if slices.Equal(got, want) {
		return
	}
	n := 0
	for n < min(len(got), len(want)) && got[n] == want[n] {
		n++
	}
	t.Errorf("%s: %d lines, want %d; line %d differs: got %.80q, want %.80q", what, len(got), len(want), n,
		slices.Concat(got, []string{"nothing"})[n], slices.Concat(want, []string{"nothing"})[n])
}

func numbered(from, to, size int) (lines []string) {
	for n := from; n < to; n++ {
		lines = append(lines, fmt.Sprintf("line %d %s", n, strings.Repeat("x ", size/2)))
	}
	return lines
}

func join(lines []string) string { return strings.Join(lines, "\n") + "\n" }

func TestNothingAndUnfinished(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	r := read(t, path, protocol.LogsParams{})
	if len(r.Lines) != 0 || r.More || r.Gap || r.Start != (protocol.LogPos{}) || r.End != (protocol.LogPos{}) {
		t.Errorf("a missing log: %+v", r)
	}
	if err := Trim(path, 10); err != nil {
		t.Errorf("Trim of a missing log: %v", err)
	}
	end := r.End
	write(t, path, "first\r\nsec")
	r = read(t, path, protocol.LogsParams{After: &end})
	same(t, "whole lines", texts(r.Lines), []string{"first"})
	if r.Unfinished == nil || r.Unfinished.Text != "sec" || r.More {
		t.Errorf("the unfinished line: %+v", r)
	}
	if n := read(t, path, protocol.LogsParams{}); n.End != r.End || n.Unfinished == nil || len(n.Lines) != 1 {
		t.Errorf("the newest part: %+v", n)
	}
	end = r.End
	write(t, path, "ond\nthird\n")
	all, _ := forward(t, path, end)
	same(t, "the finished line", all, []string{"second", "third"})
	same(t, "backward", backward(t, path), []string{"first", "second", "third"})
}

// All parts together are the whole log, in both directions, also across a
// rotation. Each part is limited.
func TestParts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	one, two := numbered(0, 3000, 300), numbered(3000, 4500, 200)
	write(t, path, join(one))
	first := read(t, path, protocol.LogsParams{})
	same(t, "forward", firstOf(forward(t, path, protocol.LogPos{})), one)
	same(t, "backward", backward(t, path), one)
	if n := len(first.Lines); n == 0 || n*300 > maxPart+1000 || !first.More {
		t.Errorf("the newest part has %d lines, more: %v", n, first.More)
	}

	// One place in the middle, and one at the end. Both are still found after
	// the rotation, and after a log has got its first line again.
	middle := read(t, path, protocol.LogsParams{After: &protocol.LogPos{}}).End
	if err := Trim(path, 600_000); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Size() != 0 {
		t.Fatalf("after the rotation: %v, %v", fi, err)
	}
	same(t, "old, forward", firstOf(forward(t, path, protocol.LogPos{})), one)
	if all, end := forward(t, path, first.End); len(all) != 0 || end != first.End {
		t.Errorf("after the end: %d lines, %+v", len(all), end)
	}
	write(t, path, join(two))
	all := slices.Concat(one, two)
	same(t, "both, forward", firstOf(forward(t, path, protocol.LogPos{})), all)
	same(t, "both, backward", backward(t, path), all)
	same(t, "from the end of the first", firstOf(forward(t, path, first.End)), two)
	fromMiddle := firstOf(forward(t, path, middle))
	same(t, "from the middle of the first", fromMiddle, all[len(all)-len(fromMiddle):])
	if len(fromMiddle) <= len(two) || len(fromMiddle) >= len(all) {
		t.Errorf("%d lines from the middle", len(fromMiddle))
	}

	// After one more rotation these places are gone, and it says so.
	if err := Trim(path, 200_000); err != nil {
		t.Fatal(err)
	}
	write(t, path, "new\n")
	r := read(t, path, protocol.LogsParams{After: &first.End})
	same(t, "after the gap", texts(r.Lines), []string{"new"})
	if !r.Gap {
		t.Error("there is no word about the gap")
	}
	if r = read(t, path, protocol.LogsParams{Before: &first.End}); !r.Gap || r.More || len(r.Lines) != 0 {
		t.Errorf("before a place that is gone: %+v", r)
	}
	same(t, "the newest two", backward(t, path), append(two, "new"))
	for _, p := range []protocol.LogPos{{File: r.End.File, Offset: -1}, {File: "../../x", Offset: 1}, {File: r.End.File, Offset: 1 << 60}} {
		if r := read(t, path, protocol.LogsParams{After: &p}); !r.Gap {
			t.Errorf("%+v: %+v", p, r)
		}
	}
	if _, err := Read(path, protocol.LogsParams{After: &r.End, Before: &r.End}, hide); err == nil {
		t.Error("both directions at once are possible")
	}
}

func firstOf(all []string, _ protocol.LogPos) []string { return all }

// The bound holds even if nobody has rotated the log for a long time.
func TestTrimOfAHugeLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	write(t, path, join(numbered(0, 10_000, 100)))
	end := read(t, path, protocol.LogsParams{}).End
	if err := Trim(path, 50_000); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path + ".1")
	if err != nil || fi.Size() > 50_000 || fi.Size() < 40_000 {
		t.Fatalf("what is kept: %v, %v", fi, err)
	}
	all := backward(t, path)
	same(t, "the newest lines", all, numbered(10_000-len(all), 10_000, 100))
	if r := read(t, path, protocol.LogsParams{After: &end}); !r.Gap {
		t.Error("a place in what was removed is still good")
	}
	if err := Trim(path, 50_000); err != nil { // it is small, so nothing happens
		t.Fatal(err)
	}
	same(t, "again", backward(t, path), all)
}

// If the copy fails, the log stays as it is.
func TestFailedTrim(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	lines := numbered(0, 100, 100)
	write(t, path, join(lines))
	if err := os.Mkdir(path+".1", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Trim(path, 1000); err == nil {
		t.Error("the rotation worked")
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != join(lines) {
		t.Errorf("the log has changed: %d bytes, %v", len(b), err)
	}
}

// Another process has the log as its stderr, started in the same way as
// tailscaled, and goes on writing over several rotations.
func TestTrimUnderAnotherProcess(t *testing.T) {
	integ.Need(t)
	path := filepath.Join(t.TempDir(), "log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command(os.Args[0])
	c.Env = append(os.Environ(), "LOGFILE_TEST_WRITER=1")
	c.Stderr = f
	in, err := c.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	f.Close() // only the other process has it now
	done := bufio.NewReader(out)
	var all []string
	end := protocol.LogPos{}
	const limit = 10_000
	for _, l := range numbered(0, 500, 200) {
		fmt.Fprintln(in, l)
		if _, err := done.ReadString('\n'); err != nil {
			t.Fatal(err)
		}
		if err := Trim(path, limit); err != nil {
			t.Fatal(err)
		}
		var more []string
		more, end = forward(t, path, end)
		all = append(all, more...)
		for _, p := range []string{path, path + ".1"} {
			if fi, err := os.Stat(p); err == nil && fi.Size() > 2*limit {
				t.Fatalf("%s has %d bytes", p, fi.Size())
			}
		}
	}
	in.Close()
	if err := c.Wait(); err != nil {
		t.Fatal(err)
	}
	same(t, "all that was written", all, numbered(0, 500, 200))
	b, err := os.ReadFile(path)
	if err != nil || strings.ContainsRune(string(b), 0) {
		t.Errorf("there is a hole in the log, or %v", err)
	}
}

func TestLongLines(t *testing.T) {
	integ.Need(t)
	const mark = "is only in the file]"
	key := "tskey-auth-" + strings.Repeat("a", 60)
	for _, size := range []int{maxLine - 1, maxLine, maxLine + 1, maxPart - 1, maxPart, maxPart + 1, 3*maxPart + 7} {
		for _, pad := range []int{0, 1, 100, maxPart - 10} {
			path := filepath.Join(t.TempDir(), "log")
			before := "start " + strings.Repeat("y", pad)
			write(t, path, before+"\n"+strings.Repeat("z", size)+"\nend\n")
			for what, all := range map[string][]string{
				"backward": backward(t, path), "forward": firstOf(forward(t, path, protocol.LogPos{})),
			} {
				if len(all) != 3 || !strings.HasPrefix(all[0], "start ") || all[2] != "end" || !strings.HasPrefix(all[1], "z") {
					t.Fatalf("%s, %d after %d: %d lines", what, size, pad, len(all))
				}
				if cut := strings.HasSuffix(all[1], mark); cut != (size > maxLine) || len(all[1]) > maxLine+100 {
					t.Errorf("%s, %d after %d: %d bytes are shown, cut: %v", what, size, pad, len(all[1]), cut)
				}
			}
		}
	}

	// Wherever the line is cut, no part of a key or an address is shown.
	for at := maxLine - 80; at <= maxLine+5; at++ {
		path := filepath.Join(t.TempDir(), "log")
		write(t, path, strings.Repeat("w ", at/2)+key+" bob@example.com more\n")
		l := read(t, path, protocol.LogsParams{}).Lines[0]
		if strings.Contains(l.Text, "aaa") || strings.Contains(l.Private(), "bob") {
			t.Fatalf("cut at %d: %q", at, l.Text[len(l.Text)-200:])
		}
	}
}

func TestStrangeBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	write(t, path, "a\tb\x1b[31mred\x1b]0;title\x07\x00\x7f \xff\xfe \u202eевро € \u200b\U000e0001 \u0085\n\n\xc3\n")
	want := []string{`a` + "\t" + `b\x1b[31mred\x1b]0;title\x07\x00\x7f \xff\xfe \u202eевро € \u200b\U000e0001 \u0085`, "", `\xc3`}
	same(t, "strange bytes", backward(t, path), want)
	same(t, "strange bytes, forward", firstOf(forward(t, path, protocol.LogPos{})), want)
}

func TestHidden(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	text := "auth key=opaque bob@example.com\nnothing\n"
	write(t, path, text)
	got := read(t, path, protocol.LogsParams{}).Lines
	want := []protocol.LogLine{
		{Text: "auth key=[password] bob@example.com", Hidden: "auth key=[password] [email]"}, {Text: "nothing"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != text {
		t.Errorf("the file has changed: %q, %v", b, err)
	}
}
