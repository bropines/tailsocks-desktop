package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// A trusted pause is kept separately from Enabled: the daemon remains running.
// A user action clears it under op, the same lock as the automatic change.
func (i *Instance) trustedPauseFile() string {
	return filepath.Join(i.cfg.Dir(i.acc.ID), "trusted-pause")
}

// HasTrustedPause says whether a previous layer left a pause to reconcile.
func (i *Instance) HasTrustedPause() (bool, error) {
	_, err := os.Stat(i.trustedPauseFile())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (i *Instance) clearTrustedPause() error {
	_, err := os.Stat(i.trustedPauseFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read trusted-network pause: %w", err)
	}
	_, err = account.RemoveDurable(i.trustedPauseFile())
	if err != nil {
		return fmt.Errorf("clear trusted-network pause: %w", err)
	}
	return nil
}

// TrustedNetwork reconciles the connection. enabled is read while holding op,
// so it cannot race with a stop that records the user's intent under that lock.
// An unknown network is passed as trusted=false. A marker is written before
// disconnecting, so recovery after interruption can finish the same change.
func (i *Instance) TrustedNetwork(ctx context.Context, trusted bool, enabled func() bool) error {
	i.op.Lock()
	defer i.op.Unlock()
	if !enabled() {
		return i.clearTrustedPause()
	}
	if err := i.needRunning(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	marker, err := os.ReadFile(i.trustedPauseFile())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read trusted-network pause: %w", err)
	}
	hasMarker := err == nil
	profile, _, err := i.lc.ProfileStatus(ctx)
	if err != nil {
		return err
	}
	prefs, err := i.lc.GetPrefs(ctx)
	if err != nil {
		return err
	}
	if hasMarker && (profile.ID == "" || string(marker) != string(profile.ID)) {
		return i.clearTrustedPause()
	}
	if trusted {
		if !prefs.WantRunning {
			return nil
		}
		if profile.ID == "" {
			return fmt.Errorf("%w: no saved profile for a trusted-network pause", ErrState)
		}
		if !hasMarker {
			if _, err := account.WriteDurable(i.trustedPauseFile(), []byte(profile.ID)); err != nil {
				return fmt.Errorf("record trusted-network pause: %w", err)
			}
		}
		return i.setLocked(ctx, protocol.SetParams{Connected: new(false)})
	}
	if !hasMarker {
		return nil
	}
	if !prefs.WantRunning {
		if err := i.setLocked(ctx, protocol.SetParams{Connected: new(true)}); err != nil {
			return err
		}
	}
	return i.clearTrustedPause()
}
