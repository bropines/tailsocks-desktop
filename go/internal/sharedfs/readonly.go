package sharedfs

import (
	"context"
	"io/fs"
	"os"

	"github.com/tailscale/xnet/webdav"
)

// ReadOnly refuses all changes, including writes through an opened file.
func ReadOnly(base webdav.FileSystem) webdav.FileSystem { return readOnlyFS{base} }

type readOnlyFS struct{ webdav.FileSystem }

func (r readOnlyFS) Mkdir(context.Context, string, os.FileMode) error { return fs.ErrPermission }
func (r readOnlyFS) RemoveAll(context.Context, string) error          { return fs.ErrPermission }
func (r readOnlyFS) Rename(context.Context, string, string) error     { return fs.ErrPermission }
func (r readOnlyFS) OpenFile(ctx context.Context, name string, flag int, perm os.FileMode) (webdav.File, error) {
	if flag&(os.O_WRONLY|os.O_RDWR|os.O_CREATE|os.O_TRUNC|os.O_APPEND) != 0 {
		return nil, fs.ErrPermission
	}
	f, err := r.FileSystem.OpenFile(ctx, name, flag, perm)
	if err != nil {
		return nil, err
	}
	return readOnlyFile{f}, nil
}

type readOnlyFile struct{ webdav.File }

func (readOnlyFile) Write([]byte) (int, error) { return 0, fs.ErrPermission }
