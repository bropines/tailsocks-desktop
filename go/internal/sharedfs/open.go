package sharedfs

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"runtime"
)

// Opening a pipe (FIFO) waits until somebody uses its other end, with a thread
// for each request, and Go ends a program with too many threads. Opening a
// device can do something. So only files and folders are opened:
//
//   - What is something else is not opened at all. If it takes the place of a
//     file after that check, it is opened so that nothing waits, and closed
//     before anything is read. Only then could a device notice that.
//   - A folder in which something changes is only opened as a folder.

var errKind = fmt.Errorf("it is neither a file nor a folder: %w", fs.ErrPermission)

func checkKind(fi os.FileInfo) error {
	others := fs.ModeDevice | fs.ModeCharDevice | fs.ModeNamedPipe | fs.ModeSocket
	if runtime.GOOS != "windows" { // where it can be a file of OneDrive
		others |= fs.ModeIrregular
	}
	if fi.Mode()&others != 0 {
		return errKind
	}
	return nil
}

// open opens a file or a folder that is there.
func open(ctx context.Context, path string, flag int) (*os.File, error) {
	fi, err := os.Stat(path)
	if err == nil {
		err = checkKind(fi)
	}
	if err != nil {
		return nil, err
	}
	f, err := openAtOnce(ctx, path, flag)
	if err != nil {
		return nil, err
	}
	if fi, err = f.Stat(); err == nil {
		err = checkKind(fi)
	}
	if err == nil {
		err = waitAsUsual(f)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
