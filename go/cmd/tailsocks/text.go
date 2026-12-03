package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/words"
)

// The tools for AI agents, which run in tailsocksd, need these too.
func clean(s string) string               { return words.Clean(s) }
func cleanLog(s string) string            { return words.CleanLog(s) }
func stateWord(a protocol.Account) string { return words.State(a) }
func onlineWord(n protocol.Node) string   { return words.Online(n) }
func rank(state string) int               { return words.Rank(state) }
func findDevice(nodes []protocol.Node, name string) (protocol.Node, error) {
	return words.FindDevice(nodes, name)
}

// complain prints an error of one or more lines.
func (a *app) complain(format string, args ...any) {
	fmt.Fprint(a.errOut, "tailsocks: ")
	for line := range strings.Lines(fmt.Sprintf(format, args...)) {
		fmt.Fprintln(a.errOut, clean(strings.TrimSpace(line)))
	}
}

// jsonText is v as one line or indented. encoding/json leaves some characters
// as they are that clean replaces. They can only be in strings, so here they
// become escapes, which mean the same.
func jsonText(v any, indent bool) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	if indent {
		var out bytes.Buffer
		if err := json.Indent(&out, b, "", "  "); err != nil {
			return "", err
		}
		b = out.Bytes()
	}
	var out strings.Builder
	for _, r := range string(b) {
		switch {
		case unicode.IsPrint(r) || r == '\n':
			out.WriteRune(r)
		case r > 0xffff:
			r -= 0x10000
			fmt.Fprintf(&out, `\u%04x\u%04x`, 0xd800+r>>10, 0xdc00+r&0x3ff)
		default:
			fmt.Fprintf(&out, `\u%04x`, r)
		}
	}
	return out.String() + "\n", nil
}

// table aligns the columns. Empty cells become "-".
func table(rows [][]string) string {
	var out strings.Builder
	w := tabwriter.NewWriter(&out, 0, 0, 2, ' ', 0)
	for _, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = cmp.Or(clean(cell), "-")
		}
		fmt.Fprintln(w, strings.Join(cells, "\t"))
	}
	w.Flush()
	return out.String()
}

func exitNodeText(a protocol.Account) string {
	i := slices.IndexFunc(a.Peers, func(n protocol.Node) bool { return n.ID == a.ExitNode })
	switch {
	case i >= 0 && a.Peers[i].Online:
		return a.Peers[i].Name
	case i >= 0:
		return a.Peers[i].Name + " (offline)"
	case a.ExitNode != "" && a.State == "Running" && a.Self != nil:
		return a.ExitNode + " (missing)"
	}
	return a.ExitNode
}

func statusText(s protocol.Snapshot) string {
	if len(s.Accounts) == 0 {
		return "TailSocks is on. There are no accounts.\n"
	}
	rows := [][]string{{"NAME", "ID", "STATE", "USER", "ADDRESS", "EXIT NODE", "SOCKS5", "HTTP"}}
	var notes strings.Builder
	for _, a := range s.Accounts {
		var ip string
		if a.Self != nil && len(a.Self.IPs) > 0 {
			ip = a.Self.IPs[0]
		}
		rows = append(rows, []string{a.Name, a.ID, stateWord(a), a.User, ip, exitNodeText(a), a.SocksAddr, httpText(a)})
		if a.Problem != "" {
			fmt.Fprintf(&notes, "%s: problem: %s\n", a.ID, clean(a.Problem))
		}
		if a.LoginURL != "" {
			fmt.Fprintf(&notes, "%s: to log in, open %s\n", a.ID, clean(a.LoginURL))
		}
	}
	return table(rows) + notes.String()
}
