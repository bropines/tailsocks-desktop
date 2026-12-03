package server

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/backup"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

func init() {
	handle(protocol.MethodBackupCreate, func(s *Server, _ context.Context, p protocol.BackupCreateParams) (any, error) {
		return s.createBackup(p)
	})
	handle(protocol.MethodBackupInspect, func(s *Server, _ context.Context, p protocol.BackupInspectParams) (any, error) {
		return s.inspectBackup(p)
	})
	handle(protocol.MethodBackupRestore, func(s *Server, ctx context.Context, p protocol.BackupRestoreParams) (any, error) {
		return s.restoreBackup(ctx, p)
	})
	handle(protocol.MethodBackupPresets, func(s *Server, _ context.Context, p protocol.BackupPresetsParams) (any, error) {
		return s.importPresets(p)
	})
}

func (s *Server) createBackup(p protocol.BackupCreateParams) (protocol.BackupFile, error) {
	var none protocol.BackupFile
	if err := backup.CheckApp(p.App); err != nil {
		return none, bad("%v", err)
	}
	c := backup.Contents{Version: s.opt.Version, App: p.App}
	unknown := []string{}
	for _, a := range s.accounts() {
		i, err := s.instance(a.ID)
		if err != nil {
			return none, err
		}
		saved, err := i.Saved()
		if err != nil {
			return none, err
		}
		if saved.Prefs == nil {
			unknown = append(unknown, saved.Name)
		}
		c.Accounts = append(c.Accounts, saved)
	}
	// A backup without some of them would look like a whole one.
	presets, err := s.presets.List()
	if err != nil {
		return none, fmt.Errorf("the saved proxies cannot be read: %w", err)
	}
	c.Presets = backup.PresetsOf(presets)
	file, err := backup.Seal(c, p.Password, supervisor.CheckProxyAuth)
	return protocol.BackupFile{Data: file, Hash: backup.Hash(file), Unknown: unknown, HasPresets: true}, err
}

// inspectBackup changes nothing. The answer has no password.
func (s *Server) inspectBackup(p protocol.BackupInspectParams) (protocol.BackupContents, error) {
	c, err := backup.Open(p.Data, p.Password, supervisor.CheckProxyAuth)
	if err != nil {
		return protocol.BackupContents{}, err
	}
	out := protocol.BackupContents{Hash: backup.Hash(p.Data), Version: c.Version, App: c.App, Accounts: []protocol.BackupAccount{}}
	for n, saved := range c.Accounts {
		a := protocol.BackupAccount{Name: saved.Name, ControlURL: saved.ControlURL, Changes: []protocol.BackupChange{}}
		if n < len(p.Targets) {
			a.Target = p.Targets[n]
		}
		now := newState()
		if a.Target != "" {
			now, err = s.beforeRestore(a.Target)
		}
		if err != nil {
			a.Problem, err = err.Error(), nil
		} else {
			a.Changes = s.backupChanges(now, saved, a.Target)
			a.Plan = backup.Plan(out.Hash, n, a.Target, a.Changes)
		}
		out.Accounts = append(out.Accounts, a)
	}
	if len(c.Presets) == 0 {
		return out, nil
	}
	now, err := s.presets.List()
	out.Presets = backup.PresetChanges(now, c.Presets)
	if err != nil {
		// Without all of them nobody knows what would be added or replaced.
		out.PresetsProblem = err.Error()
		for n := range out.Presets {
			out.Presets[n].Action, out.Presets[n].Here, out.Presets[n].Now = "", "", ""
		}
		return out, nil
	}
	out.PresetsPlan = backup.PresetPlan(out.Hash, now, out.Presets)
	return out, nil
}

func (s *Server) importPresets(p protocol.BackupPresetsParams) (out protocol.BackupPresetsImported, err error) {
	c, err := openShown(p.Data, p.Hash, p.Password)
	if err != nil {
		return out, err
	}
	var refused error
	warning, err := s.presets.Import(func(now []account.Preset) (changes []account.PresetChange, err error) {
		defer func() { refused = err }()
		shown := backup.PresetChanges(now, c.Presets)
		if len(c.Presets) == 0 || backup.PresetPlan(p.Hash, now, shown) != p.Plan {
			return nil, &protocol.Error{Code: protocol.CodeBackupChanged, Message: "the import would change other saved proxies now than what was shown, so nothing was changed. Look at it again"}
		}
		if changes, err = backup.MergePresets(now, c.Presets, shown, p.Replace); err != nil {
			return nil, err
		}
		out.Replaced = len(p.Replace)
		out.Added = len(changes) - out.Replaced
		return changes, nil
	})
	switch {
	case refused != nil:
		return protocol.BackupPresetsImported{}, refused
	case errors.Is(err, account.ErrPresetsUnknown):
		return protocol.BackupPresetsImported{}, err
	case err != nil:
		return protocol.BackupPresetsImported{}, &protocol.Error{Code: protocol.CodeBackupNothing, Message: err.Error()}
	case warning != nil:
		out.Warning = warning.Error()
	}
	return out, nil
}

// openShown only opens the file that was shown.
func openShown(data []byte, hash, password string) (backup.Contents, error) {
	if backup.Hash(data) != hash {
		return backup.Contents{}, &protocol.Error{Code: protocol.CodeBackupChanged, Message: "the backup file is another one now than the one that was shown, so nothing was changed. Choose it again"}
	}
	return backup.Open(data, password, supervisor.CheckProxyAuth)
}

// newState is how every new account begins.
func newState() backup.State { return backup.StateOf(account.Account{}) }

func (s *Server) beforeRestore(id string) (backup.State, error) {
	i, err := s.instance(id)
	if err == nil {
		err = s.record(id, func() error { return s.canRestore(id) })()
	}
	if err != nil {
		return backup.State{}, err
	}
	return i.BeforeRestore()
}

// canRestore needs mu. An account can be on although it does not run, for
// example while all of them are stopped for an update.
func (s *Server) canRestore(id string) error {
	if s.closing {
		return fmt.Errorf("%w: tailsocksd is ending", supervisor.ErrState)
	}
	if slices.ContainsFunc(s.store.List(), func(a account.Account) bool { return a.ID == id && a.Enabled }) {
		return fmt.Errorf("%w: stop the account first", supervisor.ErrState)
	}
	return nil
}

func (s *Server) backupChanges(now backup.State, saved backup.Account, target string) []protocol.BackupChange {
	return backup.Changes(now, saved, target == "", func(list string) error {
		_, ports, err := account.ParsePorts(list)
		if err != nil {
			return err
		}
		return s.checkOpenPorts(ports)
	})
}

func (s *Server) restoreBackup(ctx context.Context, p protocol.BackupRestoreParams) (protocol.BackupRestored, error) {
	var none protocol.BackupRestored
	hash := p.Hash
	c, err := openShown(p.Data, hash, p.Password)
	if err != nil {
		return none, err
	}
	if p.Account < 0 || p.Account >= len(c.Accounts) {
		return none, bad("%s: there is no such account in the file", protocol.MethodBackupRestore)
	}
	saved := c.Accounts[p.Account]
	merge := func(now backup.State) (backup.State, error) {
		changes := s.backupChanges(now, saved, p.Target)
		if backup.Plan(hash, p.Account, p.Target, changes) != p.Plan {
			return backup.State{}, &protocol.Error{Code: protocol.CodeBackupChanged, Message: "the restore would change something else now than what was shown, so nothing was changed. Look at it again"}
		}
		return backup.Merge(now, saved, p.Target == "", changes, p.Allow, p.Keep)
	}
	id, warning := p.Target, error(nil)
	if id == "" {
		id, warning, err = s.restoreNew(ctx, saved, merge)
	} else {
		warning, err = s.restoreInto(id, merge)
	}
	if err != nil {
		return none, err
	}
	out := protocol.BackupRestored{ID: id}
	// The daemons of other accounts may need it too. What could not be written
	// is also in the views, and is tried again.
	if warning = errors.Join(warning, s.cfg.UpdateReach()); warning != nil {
		out.Warning = warning.Error()
	}
	s.changed()
	return out, nil
}

func (s *Server) restoreInto(id string, merge func(backup.State) (backup.State, error)) (warning, err error) {
	i, err := s.instance(id)
	if err != nil {
		return nil, err
	}
	if err := s.record(id, func() error { return s.canRestore(id) })(); err != nil {
		return nil, err
	}
	return i.Restore(merge, func(o account.Options, n account.Settings) error {
		return s.record(id, func() error {
			if err := s.canRestore(id); err != nil {
				return err
			}
			return s.store.Restore(id, o, n)
		})()
	})
}

// restoreNew makes an account that is off, with an ID and ports of its own.
func (s *Server) restoreNew(ctx context.Context, saved backup.Account, merge func(backup.State) (backup.State, error)) (id string, warning, err error) {
	next, err := merge(newState())
	if err != nil {
		return "", nil, err
	}
	_, opened, err := account.ParsePorts(next.Settings.OpenPorts)
	if err != nil {
		return "", nil, err
	}
	free := s.notTailcat(portBusy(ctx)) // not with s.mu
	busy := func(port int) error {
		if slices.Contains(opened, account.Port{Number: port}) {
			return fmt.Errorf("port %d is opened to the tailnet by the restored settings", port)
		}
		return free(port)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing {
		return "", nil, fmt.Errorf("%w: tailsocksd is ending", supervisor.ErrState)
	}
	if err := s.cfg.FinishRestore(s.exists); err != nil {
		return "", nil, err
	}
	a, err := s.store.Prepare(saved.Name, saved.ControlURL, busy)
	if err != nil {
		return "", nil, err
	}
	warning, err = s.cfg.RestoreNew(a, next, s.exists, func(a account.Account) error {
		if err := s.store.Insert(a); err != nil {
			return err
		}
		i, err := supervisor.New(s.cfg, a)
		if err != nil {
			return errors.Join(err, s.store.Remove(a.ID))
		}
		s.instances[a.ID] = i
		return nil
	})
	return a.ID, warning, err
}

// exists needs mu.
func (s *Server) exists(id string) bool {
	return slices.ContainsFunc(s.store.List(), func(a account.Account) bool { return a.ID == id })
}

// finishRestore is for the start of the layer.
func (s *Server) finishRestore() {
	if err := s.cfg.FinishRestore(s.exists); err != nil {
		s.opt.Logf("%v", err)
	}
}

func (s *Server) loginPrefsUsed(id string) error {
	return s.record(id, func() error { return s.store.LoginPrefsUsed(id) })()
}
