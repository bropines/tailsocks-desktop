package supervisor

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/backup"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"tailscale.com/ipn"
)

// Backups, see docs/BACKUP.md. What is in one is in accounts.json and in the
// files of the passwords, which change only with op. Nothing is read from
// tailscaled.state. So nothing has to be stopped for a backup.
//
// A restore has one moment at which it happens: when accounts.json is
// replaced. The new passwords are written before that, under new random names
// that only the new accounts.json knows, and the old ones are deleted after
// it. Whenever the layer ends, an account is as it was or as it will be. A
// password whose file got lost keeps its account from starting.

// backupStep is called before each step of a restore. Tests fail there, and
// look at what a crash would leave.
var backupStep = func(string) error { return nil }

// Saved returns what a backup of this account has.
func (i *Instance) Saved() (backup.Account, error) {
	i.op.Lock()
	defer i.op.Unlock()
	state, err := i.savedLocked()
	if err != nil {
		return backup.Account{}, fmt.Errorf("the account %q: %w", i.name(), err)
	}
	return state.Saved(i.name(), i.acc.ControlURL)
}

func (i *Instance) name() string {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.acc.Name
}

// savedLocked also returns the state if a password cannot be read, which is
// the error then. It needs op.
func (i *Instance) savedLocked() (backup.State, error) {
	i.mu.Lock()
	acc := i.acc
	var running *account.LoginPrefs
	// Before a login, what tailscaled says is only its default.
	known := slices.Contains([]string{ipn.Running.String(), ipn.Stopped.String(), ipn.Starting.String(), ipn.NeedsMachineAuth.String()}, i.view.State)
	if p := i.view.Prefs; p != nil && known && i.view.Process == protocol.ProcessRunning {
		running = &account.LoginPrefs{ShieldsUp: p.ShieldsUp, AcceptRoutes: p.AcceptRoutes, ExitNodeLAN: p.ExitNodeLAN, TailnetDNSOff: p.TailnetDNSOff}
	}
	i.mu.Unlock()
	state := backup.StateOf(acc)
	if state.Prefs = running; running == nil && acc.LoginPrefs != (account.LoginPrefs{}) {
		state.Prefs = &acc.LoginPrefs
	}
	var errs []error
	if rev := acc.Options.ProxyAuth; rev != "" {
		if auth, err := i.readProxyAuth(rev); err == nil {
			state.ProxyAuth = &auth
		} else {
			state.ProxyAuthUnknown, errs = true, append(errs, fmt.Errorf("its proxy password cannot be read: %w", err))
		}
	}
	password, err := controlPassword(i.cfg.Dir(acc.ID), acc.Options)
	if err != nil {
		state.ControlPasswordUnknown, errs = true, append(errs, err)
	}
	state.ControlProxyPassword = password
	return state, errors.Join(errs...)
}

// BeforeRestore says how the account is now. It must be stopped.
func (i *Instance) BeforeRestore() (backup.State, error) {
	i.op.Lock()
	defer i.op.Unlock()
	return i.beforeRestoreLocked()
}

func (i *Instance) beforeRestoreLocked() (backup.State, error) {
	i.mu.Lock()
	process := i.view.Process
	i.mu.Unlock()
	if process != protocol.ProcessStopped || i.left {
		return backup.State{}, fmt.Errorf("%w: stop the account first, it is %s", ErrState, process)
	}
	p, err := i.find()
	if err != nil {
		return backup.State{}, fmt.Errorf("%w: it is not known whether the account is really stopped: %w", ErrState, err)
	}
	if p.PID != 0 {
		return backup.State{}, fmt.Errorf("%w: stop the account first, its process %d still runs", ErrState, p.PID)
	}
	state, _ := i.savedLocked() // a password that cannot be read can be replaced
	return state, nil
}

// Restore changes a stopped account in one step, and starts nothing. merge
// gets what the account has now. warning is what did not work after that step.
func (i *Instance) Restore(merge func(now backup.State) (backup.State, error), record func(account.Options, account.Settings) error) (warning, err error) {
	i.op.Lock()
	defer i.op.Unlock()
	now, err := i.beforeRestoreLocked()
	if err != nil {
		return nil, err
	}
	next, err := merge(now)
	if err != nil {
		return nil, err
	}
	o, s := i.options(), i.settings()
	if err := next.Apply(&o, &s); err != nil {
		return nil, err
	}
	old := i.options()
	err = i.writePasswords(now, next, &o)
	if o.ProxyAuth != old.ProxyAuth {
		// The user had opened the proxies to the local network with the
		// password of that time. With LANReturn the next start would open
		// them with the one from the file. See lan.go.
		o.CloseLAN()
	}
	if err == nil {
		err = backupStep("record")
	}
	if err == nil {
		err = record(o, s)
	}
	if err != nil {
		return nil, errors.Join(err, i.cleanProxyAuth(old.ProxyAuth), i.dropOldSecretsLocked())
	}
	i.update(func(v *protocol.Account) {
		i.acc.Options, i.acc.Settings = o, s
		*v = i.blank(v.Process, v.Problem)
	})
	warning = backupStep("clean")
	if warning == nil {
		warning = errors.Join(i.cleanProxyAuth(o.ProxyAuth), i.dropOldSecretsLocked())
	}
	return warning, nil
}

// writePasswords stores those that are new, and puts their names into o. The
// account does not use them until o is recorded.
func (i *Instance) writePasswords(now, next backup.State, o *account.Options) error {
	// An account that needs a password keeps needing one until that is gone
	// on purpose.
	switch {
	case next.ProxyAuth == nil && !next.ProxyAuthUnknown:
		o.ProxyAuth = ""
	case next.ProxyAuth != nil && (now.ProxyAuth == nil || *now.ProxyAuth != *next.ProxyAuth):
		rev := rand.Text()
		err := backupStep("proxy password")
		if err == nil {
			err = i.writeProxyAuth(rev, *next.ProxyAuth)
		}
		if err != nil {
			return fmt.Errorf("the proxy password could not be stored: %w", err)
		}
		o.ProxyAuth = rev
	}
	switch {
	case next.ControlProxyPassword == "" && !next.ControlPasswordUnknown:
		o.ControlProxySecret = ""
	case next.ControlProxyPassword != "" && now.ControlProxyPassword != next.ControlProxyPassword:
		rev := strings.ToLower(rand.Text())
		err := backupStep("control password")
		if err == nil {
			err = account.WriteSecret(i.cfg.Dir(i.acc.ID), controlSecret+rev, next.ControlProxyPassword)
		}
		if err != nil {
			return fmt.Errorf("the password of the proxy for the control server could not be stored: %w", err)
		}
		o.ControlProxySecret = rev
	}
	return nil
}

// The folder of an account that is being restored has its passwords before
// anything knows the account. This note has the name of that folder, so that
// nothing stays there after a crash.
type restoring struct {
	ID string `json:"id"`
}

func (c *Config) restoringFile() string { return filepath.Join(c.Root, "restoring.json") }

// FinishRestore deletes what the crash of a restore has left, if the account
// did not come to be. exists says whether there is an account with this ID.
func (c *Config) FinishRestore(exists func(id string) bool) error {
	b, err := os.ReadFile(c.restoringFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var r restoring
	if err == nil {
		err = json.Unmarshal(b, &r)
	}
	if err == nil && !account.GoodID(r.ID) {
		err = errors.New("it names no account")
	}
	if err == nil && !exists(r.ID) {
		err = os.RemoveAll(c.Dir(r.ID))
	}
	if err == nil {
		err = os.Remove(c.restoringFile())
	}
	if err != nil {
		return fmt.Errorf("an earlier restore could not be cleaned up, see %s: %w", c.restoringFile(), err)
	}
	return nil
}

// RestoreNew makes the account, which is from Store.Prepare. insert records
// all of it in one step. FinishRestore must have worked before. warning is as
// in Restore.
func (c *Config) RestoreNew(acc account.Account, next backup.State, exists func(id string) bool, insert func(account.Account) error) (warning, err error) {
	if err := next.Apply(&acc.Options, &acc.Settings); err != nil {
		return nil, err
	}
	if next.Prefs != nil {
		acc.LoginPrefs = *next.Prefs
	}
	b, err := json.Marshal(restoring{acc.ID})
	if err != nil {
		return nil, err
	}
	if err = backupStep("note"); err == nil {
		err = account.WriteFile(c.restoringFile(), b)
	}
	if err != nil {
		return nil, fmt.Errorf("the restore could not begin: %w", err)
	}
	if err = backupStep("folder"); err == nil {
		err = os.Mkdir(c.Dir(acc.ID), 0o700) // if it is there, it is not ours
	}
	if err != nil {
		return nil, errors.Join(err, os.Remove(c.restoringFile()))
	}
	err = (&Instance{cfg: c, acc: acc}).writePasswords(backup.State{}, next, &acc.Options)
	if err == nil {
		err = backupStep("record")
	}
	if err == nil {
		err = insert(acc)
	}
	if err != nil {
		return nil, errors.Join(err, c.FinishRestore(exists))
	}
	if warning = backupStep("clean"); warning == nil {
		warning = c.FinishRestore(exists)
	}
	return warning, nil
}
