package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	// Longer than anything the layer does for one request, such as stopping an
	// account while another operation on it ends.
	answerTimeout = time.Minute
	// For tailscaled to do what it was told.
	stateTimeout = 30 * time.Second
	// How long an account that has just started may take to find out whether
	// it needs a login.
	settleTimeout = 10 * time.Second

	// How long a login may go on after the first problem. tailscaled repeats a
	// refused login, and its message may still be about the one before.
	problemTimeout = 5 * time.Second

	loginTimeout = 5 * time.Minute
	maxKey       = 4096
)

var errTimeout = errors.New("timeout")

func (a *app) call(c *client.Client, method string, params, result any) error {
	ctx, cancel := context.WithTimeout(a.ctx, answerTimeout)
	defer cancel()
	return answerError(c.Call(ctx, method, params, result))
}

func answerError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("TailSocks did not answer in time; whether it did what was asked is not known")
	}
	return err
}

// wait follows an account until ok returns true or an error. It connects again,
// because only the first snapshot of a connection is certainly newer than the
// answer to the last call.
func (a *app) wait(id string, limit time.Duration, ok func(protocol.Account) (bool, error)) (acc protocol.Account, err error) {
	c, err := a.connect()
	if err != nil {
		return acc, err
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(a.ctx, limit)
	defer cancel()
	var okErr error
	err = c.Watch(ctx, func(s protocol.Snapshot) bool {
		i := slices.IndexFunc(s.Accounts, func(a protocol.Account) bool { return a.ID == id })
		if i < 0 {
			okErr = errors.New("the account was removed meanwhile")
			return true
		}
		acc = s.Accounts[i]
		var done bool
		done, okErr = ok(acc)
		return done || okErr != nil
	})
	if okErr != nil {
		return acc, okErr
	}
	if errors.Is(err, context.DeadlineExceeded) {
		err = fmt.Errorf("%w after %v: %s is still %q", errTimeout, limit, acc.Name, stateWord(acc))
		if acc.Problem != "" {
			err = fmt.Errorf("%w: %s", err, acc.Problem)
		}
	}
	return acc, err
}

// running waits for the account's tailscaled. It does not wait for the next try
// after a failure.
func running(a protocol.Account) (bool, error) {
	switch a.Process {
	case protocol.ProcessRunning:
		return a.State != "", nil
	case protocol.ProcessStopped:
		return false, fmt.Errorf("%s is stopped; start it with: tailsocks start %s", a.Name, a.ID)
	case protocol.ProcessWaiting:
		return false, fmt.Errorf("%s does not work, TailSocks will try again: %s", a.Name, a.Problem)
	case protocol.ProcessFailed:
		return false, fmt.Errorf("%s does not work: %s", a.Name, a.Problem)
	}
	return false, nil
}

// settled waits until it is clear whether the account is connected.
func settled(a protocol.Account) (bool, error) {
	if ok, err := running(a); !ok {
		return false, err
	}
	switch a.State {
	case "NoState", "Starting":
		return false, nil
	case "Running":
		return a.Self != nil, nil
	}
	return true, nil
}

func connected(a protocol.Account) (bool, error) {
	ok, err := settled(a)
	if !ok {
		return false, err
	}
	switch a.State {
	case "Running":
		return true, nil
	case "NeedsLogin":
		return false, fmt.Errorf("%s needs a login: tailsocks login %s", a.Name, a.ID)
	case "NeedsMachineAuth":
		return false, fmt.Errorf("an admin of the network must approve %s first", a.Name)
	}
	return false, nil
}

// devices waits until the account's devices are known.
func devices(a protocol.Account) (bool, error) {
	ok, err := settled(a)
	if ok && a.Self == nil {
		return false, fmt.Errorf("the devices are not known: %s is %q", a.Name, stateWord(a))
	}
	return ok, err
}

func (a *app) report(acc protocol.Account) {
	fmt.Fprintf(a.out, "%s: %s\n", clean(acc.Name), clean(stateWord(acc)))
	if acc.State == "NeedsLogin" {
		fmt.Fprintf(a.out, "To log in: tailsocks login %s\n", acc.ID)
	}
}

func (a *app) status(args []string) error {
	fs := a.flags()
	asJSON := fs.Bool("json", false, "")
	watch := fs.Bool("watch", false, "")
	if _, err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	c, err := a.connect()
	if err != nil {
		return err
	}
	defer c.Close()
	last := ""
	var textErr error
	err = c.Watch(a.ctx, func(s protocol.Snapshot) bool {
		text := ""
		if *asJSON {
			text, textErr = jsonText(s, !*watch)
		} else {
			text = statusText(s)
		}
		if textErr != nil {
			return true
		}
		if text != last { // a change may be one that is not shown
			if last != "" && !*asJSON {
				fmt.Fprintln(a.out)
			}
			_, textErr = fmt.Fprint(a.out, text)
			last = text
		}
		return !*watch || textErr != nil
	})
	if textErr != nil {
		return textErr
	}
	if *watch && a.ctx.Err() != nil {
		return nil // Ctrl+C is how this ends
	}
	return err
}

func (a *app) add(args []string) error {
	fs := a.flags()
	url := fs.String("control-url", "", "")
	names, err := parse(fs, args, 1, 1)
	if err != nil {
		return err
	}
	c, err := a.connectOrStart()
	if err != nil {
		return err
	}
	defer c.Close()
	var acc protocol.Account
	if err := a.call(c, protocol.MethodAccountAdd, protocol.AddParams{Name: names[0], ControlURL: *url}, &acc); err != nil {
		return err
	}
	fmt.Fprint(a.out, table([][]string{
		{"Added:", acc.Name}, {"ID:", acc.ID}, {"SOCKS5:", acc.SocksAddr}, {"HTTP:", httpText(acc)},
	}))
	fmt.Fprintf(a.out, "To start it: tailsocks start %s\n", acc.ID)
	return nil
}

func (a *app) remove(args []string) error {
	fs := a.flags()
	yes := fs.Bool("yes", false, "")
	names, err := parse(fs, args, 1, 1)
	if err != nil {
		return err
	}
	connect := a.connect
	if *yes {
		connect = a.connectOrStart
	}
	c, err := connect()
	if err != nil {
		return err
	}
	defer c.Close()
	acc, err := findAccount(c.Snapshot().Accounts, names[0])
	if err != nil {
		return err
	}
	if !*yes {
		fmt.Fprintf(a.out, "This would delete the account %s (%s) with its keys, settings and logs.\n", clean(acc.Name), acc.ID)
		fmt.Fprintln(a.out, "Its device stays in the network until it is removed there.")
		if acc.Process != protocol.ProcessStopped {
			fmt.Fprintf(a.out, "It must be stopped first: tailsocks stop %s\n", acc.ID)
		}
		return usageError("nothing was deleted, because --yes is missing")
	}
	if err := a.call(c, protocol.MethodAccountRemove, protocol.AccountParams{ID: acc.ID}, nil); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "%s: removed\n", clean(acc.Name))
	return nil
}

// open finds the account for a command that changes it. The caller closes the
// client.
func (a *app) open(args []string) (*client.Client, protocol.Account, error) {
	var acc protocol.Account
	names, err := parse(a.flags(), args, 0, 1)
	if err != nil {
		return nil, acc, err
	}
	return a.openAccount(names[0], a.connectOrStart)
}

func (a *app) openAccount(name string, connect func() (*client.Client, error)) (*client.Client, protocol.Account, error) {
	c, err := connect()
	if err != nil {
		return nil, protocol.Account{}, err
	}
	acc, err := findAccount(c.Snapshot().Accounts, name)
	if err != nil {
		c.Close()
		return nil, acc, err
	}
	return c, acc, nil
}

func (a *app) start(args []string) error {
	c, acc, err := a.open(args)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := a.call(c, protocol.MethodAccountStart, protocol.AccountParams{ID: acc.ID}, nil); err != nil {
		return err
	}
	if acc, err = a.wait(acc.ID, stateTimeout, running); err != nil {
		return err
	}
	a.report(acc)
	return nil
}

func (a *app) stop(args []string) error {
	c, acc, err := a.open(args)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := a.call(c, protocol.MethodAccountStop, protocol.AccountParams{ID: acc.ID}, nil); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "%s: stopped\n", clean(acc.Name))
	return nil
}

func (a *app) up(args []string) error { return a.setConnected(args, true, connected) }

func (a *app) down(args []string) error {
	return a.setConnected(args, false, func(acc protocol.Account) (bool, error) {
		ok, err := running(acc)
		return ok && !slices.Contains([]string{"NoState", "Starting", "Running"}, acc.State), err
	})
}

func (a *app) setConnected(args []string, on bool, done func(protocol.Account) (bool, error)) error {
	c, acc, err := a.open(args)
	if err != nil {
		return err
	}
	defer c.Close()
	// The layer may have just found or started it.
	now, err := a.wait(acc.ID, stateTimeout, running)
	if err != nil {
		return err
	}
	if err := a.call(c, protocol.MethodAccountSet, protocol.SetParams{ID: acc.ID, Connected: &on}, nil); err != nil {
		if on && now.State == "NeedsLogin" { // the layer may refuse it, and only says why
			if _, hint := connected(now); hint != nil {
				return fmt.Errorf("%w. %v", err, hint)
			}
		}
		return err
	}
	if acc, err = a.wait(acc.ID, stateTimeout, done); err != nil {
		return err
	}
	a.report(acc)
	return nil
}

// readKey reads an auth key. Its errors hold neither the key nor the path:
// someone may have given the key instead of the file.
func (a *app) readKey(path string) (string, error) {
	in := a.in
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return "", keyError(err)
		}
		defer f.Close()
		in = f
	}
	b, err := io.ReadAll(io.LimitReader(in, maxKey+1))
	if err != nil {
		return "", keyError(err)
	}
	key := strings.TrimSpace(string(b))
	switch {
	case key == "":
		return "", errors.New("the file with the auth key is empty")
	case len(b) > maxKey || len(strings.Fields(key)) > 1:
		return "", errors.New("the file must hold only the auth key")
	}
	return key, nil
}

func keyError(err error) error {
	var path *fs.PathError
	if errors.As(err, &path) {
		err = path.Err
	}
	return fmt.Errorf("cannot read the file with the auth key: %w", err)
}

// refused says that a login seems to have failed. The layer clears the problem
// when a login starts.
func refused(a protocol.Account) bool {
	return a.Problem != "" && (a.State == "NeedsLogin" || a.State == "NoState")
}

func (a *app) login(args []string) error {
	fs := a.flags()
	file := fs.String("auth-key-file", "", "")
	limit := fs.Duration("timeout", loginTimeout, "")
	names, err := parse(fs, args, 0, 1)
	if err != nil {
		return err
	}
	if *limit <= 0 {
		return usageError("--timeout must be more than 0")
	}
	given := false
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == "auth-key-file" })
	key := ""
	if given {
		if key, err = a.readKey(*file); err != nil {
			return err
		}
	}
	c, acc, err := a.openAccount(names[0], a.connectOrStart)
	if err != nil {
		return err
	}
	defer c.Close()
	began := time.Now()
	// An account that is logged in also begins with NoState, and then the
	// layer would log it in again. NoState stays if the control server refuses
	// its key, so do not wait long.
	if acc, err = a.wait(acc.ID, min(*limit, settleTimeout), settled); err != nil {
		if ok, _ := running(acc); !errors.Is(err, errTimeout) || !ok {
			return err
		}
	}
	if err := a.call(c, protocol.MethodAccountLogin, protocol.LoginParams{ID: acc.ID, AuthKey: key}, nil); err != nil {
		return err
	}
	link, approval := "", false
	progress := func(acc protocol.Account) (bool, error) {
		if ok, err := running(acc); !ok {
			return false, err
		}
		if acc.State == "NeedsMachineAuth" && !approval {
			approval = true
			fmt.Fprintln(a.out, "Logged in. Waiting for an admin of the network to approve this device.")
		}
		if acc.LoginURL != "" && acc.LoginURL != link {
			link = acc.LoginURL
			fmt.Fprintf(a.out, "To log in, open this link:\n%s\n", clean(link))
		}
		return acc.State == "Running" && acc.Self != nil, nil
	}
	for {
		left := max(*limit-time.Since(began), time.Second).Round(time.Second)
		acc, err = a.wait(acc.ID, left, func(acc protocol.Account) (bool, error) {
			ok, err := progress(acc)
			return ok || refused(acc), err
		})
		if err != nil || !refused(acc) {
			break
		}
		acc, err = a.wait(acc.ID, problemTimeout, func(acc protocol.Account) (bool, error) {
			ok, err := progress(acc)
			return ok || !refused(acc), err
		})
		if errors.Is(err, errTimeout) {
			return fmt.Errorf("the login failed: %s", acc.Problem)
		}
		if err != nil {
			break
		}
	}
	if errors.Is(err, errTimeout) && !approval {
		hint := "The login goes on. Can the control server be reached?"
		if link != "" {
			hint = "The link still works, and tailsocks status shows what happened"
		}
		return fmt.Errorf("%w\n%s", err, hint)
	}
	if err != nil {
		return err
	}
	a.report(acc)
	return nil
}

func (a *app) peers(args []string) error {
	fs := a.flags()
	asJSON := fs.Bool("json", false, "")
	names, err := parse(fs, args, 0, 1)
	if err != nil {
		return err
	}
	acc, err := a.devices(names[0])
	if err != nil {
		return err
	}
	if *asJSON {
		text, err := jsonText(append([]protocol.Node{}, acc.Peers...), true) // never null
		if err == nil {
			_, err = fmt.Fprint(a.out, text)
		}
		return err
	}
	if len(acc.Peers) == 0 {
		fmt.Fprintf(a.out, "%s: there are no other devices\n", clean(acc.Name))
		return nil
	}
	rows := [][]string{{"NAME", "ID", "STATE", "OS", "ADDRESSES"}}
	for _, n := range acc.Peers {
		rows = append(rows, []string{n.Name, n.ID, onlineWord(n), n.OS, strings.Join(n.IPs, ", ")})
	}
	fmt.Fprint(a.out, table(rows))
	return nil
}

// devices reads an account with its devices. It does not start the layer.
func (a *app) devices(name string) (protocol.Account, error) {
	c, acc, err := a.openAccount(name, a.connect)
	if err != nil {
		return acc, err
	}
	defer c.Close()
	if acc, err = a.wait(acc.ID, stateTimeout, devices); err == nil && acc.State != "Running" {
		a.complain("%s is %q, so this may be out of date", acc.Name, stateWord(acc))
	}
	return acc, err
}

func (a *app) exitNode(args []string) error {
	names, err := parse(a.flags(), args, 0, 2)
	if err != nil {
		return err
	}
	if names[1] == "" {
		return a.listExitNodes(names[0])
	}
	c, acc, err := a.openAccount(names[0], a.connectOrStart)
	if err != nil {
		return err
	}
	defer c.Close()
	var node protocol.Node // the zero one is "none"
	switch names[1] {
	case "none":
		_, err = a.wait(acc.ID, stateTimeout, running)
	case "best":
		if acc, err = a.wait(acc.ID, stateTimeout, devices); err == nil {
			node.ID, err = a.bestExitNode(c, acc)
		}
	default:
		if acc, err = a.wait(acc.ID, stateTimeout, devices); err == nil {
			node, err = findExitNode(acc.Peers, names[1])
		}
	}
	if err == nil && names[1] != "best" { // which is already selected
		err = a.call(c, protocol.MethodAccountSet, protocol.SetParams{ID: acc.ID, ExitNode: &node.ID}, nil)
	}
	if err != nil {
		return err
	}
	acc, err = a.wait(acc.ID, stateTimeout, func(acc protocol.Account) (bool, error) {
		ok, err := running(acc)
		return ok && acc.ExitNode == node.ID, err
	})
	if err != nil {
		return fmt.Errorf("the exit node was not changed: %w", err)
	}
	if node.ID == "" {
		fmt.Fprintf(a.out, "%s: no exit node\n", clean(acc.Name))
	} else {
		fmt.Fprintf(a.out, "%s: the exit node is %s\n", clean(acc.Name), clean(exitNodeText(acc)))
	}
	return nil
}

func (a *app) listExitNodes(name string) error {
	acc, err := a.devices(name)
	if err != nil {
		return err
	}
	rows := [][]string{{"NAME", "ID", "STATE", "SELECTED"}}
	selected := acc.ExitNode == ""
	for _, n := range acc.Peers {
		row := []string{n.Name, n.ID, onlineWord(n), ""}
		if n.ID == acc.ExitNode {
			row[3], selected = "yes", true
		} else if !n.ExitNodeOption {
			continue
		}
		rows = append(rows, row)
	}
	if !selected {
		rows = append(rows, []string{"", acc.ExitNode, "missing", "yes"})
	}
	if len(rows) == 1 {
		fmt.Fprintf(a.out, "%s: there are no exit nodes\n", clean(acc.Name))
		return nil
	}
	fmt.Fprint(a.out, table(rows))
	return nil
}

func (a *app) shutdown(args []string) error {
	fs := a.flags()
	stopAccounts := fs.Bool("stop-accounts", false, "")
	if _, err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(a.ctx, answerTimeout)
	defer cancel()
	err := client.Shutdown(ctx, a.opt, *stopAccounts)
	switch {
	case errors.Is(err, client.ErrNotRunning) && !*stopAccounts:
		fmt.Fprintln(a.out, "TailSocks was already off.")
		return nil
	case errors.Is(err, client.ErrNotRunning):
		return fmt.Errorf("%w\nAccounts may still run from before. To stop one: tailsocks stop ACCOUNT", err)
	case err != nil:
		return answerError(err)
	case *stopAccounts:
		fmt.Fprintln(a.out, "TailSocks is off, and so are its accounts.")
	default:
		fmt.Fprintln(a.out, "TailSocks is off. Its accounts go on running.")
	}
	return nil
}
