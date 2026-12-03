package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// findAccount finds an account by its ID or name. name is "" if it was left
// out.
func findAccount(accounts []protocol.Account, name string) (protocol.Account, error) {
	var found []protocol.Account
	for _, a := range accounts {
		if a.ID == name {
			return a, nil
		}
		if a.Name == name || name == "" {
			found = append(found, a)
		}
	}
	var list strings.Builder
	for _, a := range found {
		fmt.Fprintf(&list, "\n  %s  %s", a.ID, clean(a.Name))
	}
	switch {
	case len(found) == 1:
		return found[0], nil
	case len(accounts) == 0:
		return protocol.Account{}, errors.New("there are no accounts; add one with: tailsocks accounts add NAME")
	case len(found) == 0:
		return protocol.Account{}, fmt.Errorf("there is no account %q", name)
	case name == "":
		return protocol.Account{}, usageError("there is more than one account, so name one:" + list.String())
	}
	return protocol.Account{}, fmt.Errorf("more than one account is called %q, so use the ID:%s", name, &list)
}

// findExitNode finds a possible exit node by its ID, its full name or the
// first part of it. Names are host names, so their case does not matter.
func findExitNode(nodes []protocol.Node, name string) (protocol.Node, error) {
	var found []protocol.Node
	other := false
	full := strings.TrimSuffix(name, ".")
	for _, n := range nodes {
		short, _, _ := strings.Cut(n.Name, ".")
		switch {
		case n.ID != name && !strings.EqualFold(n.Name, full) && !strings.EqualFold(short, name):
		case !n.ExitNodeOption:
			other = true
		case n.ID == name:
			return n, nil
		default:
			found = append(found, n)
		}
	}
	switch {
	case len(found) == 1:
		return found[0], nil
	case len(found) > 1:
		var list strings.Builder
		for _, n := range found {
			fmt.Fprintf(&list, "\n  %s  %s", n.ID, clean(n.Name))
		}
		return protocol.Node{}, fmt.Errorf("more than one exit node fits %q, so use the full name or the ID:%s", name, &list)
	case other:
		return protocol.Node{}, fmt.Errorf("the device %q is not offered as an exit node", name)
	}
	return protocol.Node{}, fmt.Errorf("there is no exit node %q", name)
}
