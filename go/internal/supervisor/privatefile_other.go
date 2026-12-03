//go:build !windows && !darwin

package supervisor

import "os"

// noAccessList has nothing to add: on Linux the group's bits are also the
// limit of an access list.
func noAccessList(*os.File) error { return nil }
