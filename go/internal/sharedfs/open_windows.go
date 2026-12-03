package sharedfs

import (
	"context"
	"os"
)

// There are no pipes in folders.
func openAtOnce(_ context.Context, path string, flag int) (*os.File, error) {
	return os.OpenFile(path, flag, 0)
}

func waitAsUsual(*os.File) error { return nil }

func openRoot(path string) (*os.Root, error) { return os.OpenRoot(path) }
