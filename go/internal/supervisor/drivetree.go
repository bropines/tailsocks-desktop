package supervisor

import (
	"context"
	"errors"
	"fmt"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
)

// folderPath checks a folder that can be downloaded: a share, or one in it.
func folderPath(path []string) error {
	if len(path) < 2 {
		return fmt.Errorf("%w: only a share or a folder in it can be downloaded", taildrive.ErrPath)
	}
	return taildrive.CheckPath(path)
}

// walkShared takes as long as the question to the user may take, also for the
// download. So what could be counted can be downloaded too.
func (i *Instance) walkShared(ctx context.Context, path []string) (tree *taildrive.Tree, err error) {
	ctx, cancel := context.WithTimeout(ctx, driveTimeout)
	defer cancel()
	root, err := i.driveRoot(ctx)
	if err == nil {
		tree, err = i.drive().Walk(ctx, root, path)
	}
	return tree, i.driveError(err, path)
}

// DriveMeasure needs no i.op, like DriveList.
func (i *Instance) DriveMeasure(ctx context.Context, p protocol.DriveMeasureParams) (m protocol.DriveMeasure, err error) {
	if err := folderPath(p.Path); err != nil {
		return m, err
	}
	m.Limits = taildrive.Limits
	tree, err := i.walkShared(ctx, p.Path)
	var problem *taildrive.Problem
	switch {
	case errors.As(err, &problem):
		m.Problem, m.Reason = problem.Code, problem.Text
		return m, nil
	case err != nil:
		return m, err
	}
	m.Tree, m.Over = tree.Counts(), tree.Over
	return m, nil
}
