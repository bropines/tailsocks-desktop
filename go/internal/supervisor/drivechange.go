package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrop"
)

// Changes of other devices' shares need no i.op, like DriveList: the other
// device may take long to answer, and a stop ends them anyway.

// driveAsk runs f with the root of the paths, within the time of a call.
func (i *Instance) driveAsk(ctx context.Context, path []string, f func(ctx context.Context, c taildrive.Client, root []string) error) error {
	ctx, cancel := context.WithTimeout(ctx, driveTimeout)
	defer cancel()
	root, err := i.driveRoot(ctx)
	if err == nil {
		err = f(ctx, i.drive(), root)
	}
	return i.driveError(err, path)
}

// driveProblem splits a known problem off err.
func driveProblem(err error) (code, reason string, rest error) {
	var p *taildrive.Problem
	if errors.As(err, &p) {
		return p.Code, p.Text, nil
	}
	return "", "", err
}

func (i *Instance) DriveMkdir(ctx context.Context, p protocol.DriveMkdirParams) (c protocol.DriveChange, err error) {
	if err := checkInShare(p.Path); err != nil {
		return c, err
	}
	err = i.driveAsk(ctx, p.Path, func(ctx context.Context, d taildrive.Client, root []string) error {
		return d.Mkdir(ctx, root, p.Path)
	})
	c.Problem, c.Reason, err = driveProblem(err)
	return c, err
}

func (i *Instance) DriveRename(ctx context.Context, p protocol.DriveRenameParams) (c protocol.DriveChange, err error) {
	if err := checkInShare(p.Path); err != nil {
		return c, err
	}
	if err := checkInShare(p.To); err != nil {
		return c, err
	}
	if p.Path[0] != p.To[0] || p.Path[1] != p.To[1] {
		return c, fmt.Errorf("%w: it can only be moved within its share", taildrive.ErrPath)
	}
	err = i.driveAsk(ctx, p.Path, func(ctx context.Context, d taildrive.Client, root []string) error {
		return d.Move(ctx, root, p.Path, p.To)
	})
	c.Problem, c.Reason, err = driveProblem(err)
	return c, err
}

// DriveDelete checks all paths before it deletes anything. A problem of one
// is in its item, also one that is not known.
func (i *Instance) DriveDelete(ctx context.Context, p protocol.DriveDeleteParams) (r protocol.DriveDeleted, err error) {
	if len(p.Paths) == 0 || len(p.Paths) > protocol.DriveMaxItems {
		return r, fmt.Errorf("%w: 1 to %d paths can be deleted at once", taildrive.ErrLimit, protocol.DriveMaxItems)
	}
	for _, path := range p.Paths {
		if err := checkInShare(path); err != nil {
			return r, err
		}
	}
	r.Items = make([]protocol.DriveDeletedItem, len(p.Paths))
	err = i.driveAsk(ctx, nil, func(ctx context.Context, d taildrive.Client, root []string) error {
		for n, path := range p.Paths {
			item := &r.Items[n]
			item.Path = path
			err := i.driveError(d.Delete(ctx, root, path), path)
			if code, reason, rest := driveProblem(err); rest != nil {
				item.Problem, item.Reason = protocol.DriveFailed, rest.Error()
			} else {
				item.Problem, item.Reason = code, reason
			}
		}
		return nil
	})
	if code, reason, rest := driveProblem(err); rest != nil {
		return protocol.DriveDeleted{}, rest
	} else if code != "" {
		for n := range r.Items { // nothing was asked
			r.Items[n] = protocol.DriveDeletedItem{Path: p.Paths[n], Problem: code, Reason: reason}
		}
	}
	return r, nil
}

func (i *Instance) DriveRead(ctx context.Context, p protocol.DriveReadParams) (r protocol.DriveRead, err error) {
	if p.Limit < 0 || p.Limit > protocol.DriveMaxRead {
		return r, fmt.Errorf("%w: at most %d bytes can be read", taildrive.ErrLimit, protocol.DriveMaxRead)
	}
	if err := checkInShare(p.Path); err != nil {
		return r, err
	}
	err = i.driveAsk(ctx, p.Path, func(ctx context.Context, d taildrive.Client, root []string) (err error) {
		r.Data, r.Size, r.More, err = d.Read(ctx, root, p.Path, p.Limit)
		return err
	})
	if r.Problem, r.Reason, err = driveProblem(err); r.Problem != "" {
		r = protocol.DriveRead{Size: -1, Problem: r.Problem, Reason: r.Reason}
	}
	return r, err
}

// DriveUpload puts each local path into the queue, which goes on without
// i.op. One that is refused does not stop the others.
func (i *Instance) DriveUpload(p protocol.DriveUploadParams) (r protocol.DriveUploadsBegun, err error) {
	if len(p.Files) == 0 || len(p.Files) > protocol.DriveMaxItems {
		return r, fmt.Errorf("%w: 1 to %d files can be uploaded at once", taildrive.ErrLimit, protocol.DriveMaxItems)
	}
	if len(p.Folder) < 2 {
		return r, fmt.Errorf("%w: files can only go into a share or a folder in it", taildrive.ErrPath)
	}
	if err := taildrive.CheckPath(p.Folder); err != nil {
		return r, err
	}
	if err := i.needRunning(); err != nil {
		return r, err
	}
	r.Items = []protocol.DriveUploadBegun{}
	for _, local := range p.Files {
		var begun protocol.DriveUploadBegun
		if id, err := i.drop.Upload(p.Folder, local); err != nil {
			begun.Error = err.Error()
		} else {
			begun.Upload = id
		}
		r.Items = append(r.Items, begun)
	}
	return r, nil
}

func (i *Instance) CancelUpload(id string) { i.drop.CancelUpload(id) }

func checkInShare(path []string) error {
	if len(path) < 3 {
		return fmt.Errorf("%w: only what is in a share can be changed", taildrive.ErrPath)
	}
	return taildrive.CheckPath(path)
}

// shareFor is taildrop.Config.Share: the root is asked for once for each
// upload.
func (i *Instance) shareFor(ctx context.Context) (taildrop.Share, error) {
	asking, cancel := context.WithTimeout(ctx, callTimeout)
	root, err := i.driveRoot(asking)
	cancel()
	if err != nil {
		return nil, err
	}
	return remoteShare{i, root}, nil
}

// remoteShare has no time limit of its own: a file may take hours. The client
// waits for an answer only for a while.
type remoteShare struct {
	i    *Instance
	root []string
}

func (s remoteShare) Exists(ctx context.Context, path []string) (bool, error) {
	ok, err := s.i.drive().Exists(ctx, s.root, path)
	return ok, s.i.driveError(err, path)
}

func (s remoteShare) Mkdir(ctx context.Context, path []string) error {
	return s.i.driveError(s.i.drive().Mkdir(ctx, s.root, path), path)
}

func (s remoteShare) Put(ctx context.Context, path []string, body io.Reader, size int64) error {
	return s.i.driveError(s.i.drive().Put(ctx, s.root, path, body, size), path)
}

func (s remoteShare) Delete(ctx context.Context, path []string) error {
	return s.i.driveError(s.i.drive().Delete(ctx, s.root, path), path)
}
