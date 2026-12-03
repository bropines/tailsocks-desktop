// Package words has what the CLI and the tools for AI agents say in the same
// way: the states in words, how a device is found, and texts from outside.
package words

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Clean makes a text from outside safe to print. Control characters could
// change the terminal, and others such as U+202E what is seen. Other devices
// and the control server choose names and messages.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, s)
}

// CleanLog is like Clean, but a log may have tabs.
func CleanLog(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\t' && !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, s)
}

// State says in one or two words what an account does.
func State(a protocol.Account) string {
	if a.Process != protocol.ProcessRunning {
		if a.Process == protocol.ProcessWaiting {
			return "restarting"
		}
		return a.Process
	}
	switch a.State {
	case "Running":
		return "connected"
	case "Stopped":
		return "disconnected"
	case "NeedsLogin":
		return "needs login"
	case "NeedsMachineAuth":
		return "needs approval"
	case "", "NoState", "Starting":
		return "connecting"
	}
	return a.State
}

func Online(n protocol.Node) string {
	if n.Online {
		return "online"
	}
	return "offline"
}

// Rank is for sorting checks: problems come first.
func Rank(state string) int {
	switch state {
	case protocol.CheckOK:
		return 2
	case protocol.CheckUnknown:
		return 1
	}
	return 0
}

// FindDevice finds a device by its ID, its full name or the first part of it.
func FindDevice(nodes []protocol.Node, name string) (protocol.Node, error) {
	var found []protocol.Node
	full := strings.TrimSuffix(name, ".")
	for _, n := range nodes {
		short, _, _ := strings.Cut(n.Name, ".")
		if n.ID == name {
			return n, nil
		}
		if strings.EqualFold(n.Name, full) || strings.EqualFold(short, name) {
			found = append(found, n)
		}
	}
	switch len(found) {
	case 0:
		return protocol.Node{}, fmt.Errorf("there is no device %q", name)
	case 1:
		return found[0], nil
	}
	var list strings.Builder
	for _, n := range found {
		fmt.Fprintf(&list, "\n  %s  %s", n.ID, Clean(n.Name))
	}
	return protocol.Node{}, fmt.Errorf("more than one device fits %q, so use the full name or the ID:%s", name, &list)
}
