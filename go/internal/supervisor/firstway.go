package supervisor

import (
	"fmt"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/backup"
)

// BundledByeDPI says why the ByeDPI of this package cannot be used.
func (c *Config) BundledByeDPI() error {
	if _, err := c.byeDPIProgram(""); err != nil {
		return fmt.Errorf("%w: %w", ErrState, err)
	}
	return nil
}

// AddNew makes the account, which is from Store.Prepare and has its options by
// now. insert records all of it in one step. The password is for its control
// proxy and is written before that, in the same way as by a restore: nothing
// stays of it if the account does not come to be.
func (c *Config) AddNew(acc account.Account, password string, exists func(id string) bool, insert func(account.Account) error) error {
	if password == "" {
		return insert(acc)
	}
	if err := c.FinishRestore(exists); err != nil {
		return err
	}
	next := backup.StateOf(acc)
	next.ControlProxyPassword = password
	warning, err := c.RestoreNew(acc, next, exists, insert)
	if warning != nil {
		c.Logf("%v", warning) // the next start of the layer tries it again
	}
	return err
}
