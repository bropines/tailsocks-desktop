package taildrop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
)

// A whole shared folder. It is one download: its files come one after another,
// and a new folder gets them. What was saved stays if the rest is stopped.

var (
	errTreeGrown = errors.New("there is more in the folder than when it was counted, so nothing was downloaded. Count it again")
	errTreeLimit = errors.New("there is more in the folder than can be downloaded at once, so nothing was downloaded")
	// errChanged is about a file that is not what was counted.
	errChanged = errors.New("the file has changed since it was counted")
)

// DownloadTree puts a whole folder into the queue. agreed is the most that may
// be in it: what was counted, and what the user has agreed to.
func (b *Box) DownloadTree(path []string, folder string, agreed protocol.DriveTree) (id string, err error) {
	return b.addDownload(&download{
		DriveDownload: protocol.DriveDownload{Path: slices.Clone(path), Tree: &protocol.DriveSaved{}},
		agreed:        agreed,
	}, folder)
}

// countTree changes the numbers. Earlier copies of the download keep theirs.
func (b *Box) countTree(d *download, change func(saved *protocol.DriveSaved)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	saved := *d.Tree
	change(&saved)
	d.Tree = &saved
}

// loadTree also returns the new folder after an error, if it was made.
func (b *Box) loadTree(ctx context.Context, d *download) (saved, note string, err error) {
	tree, err := b.cfg.Walk(ctx, d.Path)
	if err != nil {
		return "", "", err
	}
	switch now := tree.Counts(); {
	case tree.Over != "":
		return "", "", errTreeLimit
	case now.Files > d.agreed.Files, now.Folders > d.agreed.Folders, now.Size > d.agreed.Size,
		now.Unlisted > d.agreed.Unlisted:
		return "", "", errTreeGrown
	}
	folder, err := b.destination(d, tree.Size)
	if err != nil {
		return "", "", err
	}
	b.countTree(d, func(s *protocol.DriveSaved) {
		s.AllFiles, s.AllFolders, s.Skipped, s.Unlisted = len(tree.Files), len(tree.Folders), tree.Skipped, tree.Unlisted
	})
	b.cfg.Changed()

	made := make([]string, len(tree.Folders))
	for n, f := range tree.Folders {
		parent := folder
		if n > 0 {
			parent = made[f.Parent]
		}
		if err := ctx.Err(); err != nil {
			return made[0], "", err
		}
		if made[n], err = newFolder(parent, foreign(f.Name)); err != nil {
			return made[0], "", err
		}
		b.countTree(d, func(s *protocol.DriveSaved) { s.Folders++ })
	}

	var first error // of a file
	failed, shown := 0, time.Now()
	for _, f := range tree.Files {
		before := d.loaded.Load()
		err := ctx.Err()
		if err == nil {
			var said string
			if said, err = b.loadInTree(ctx, d, tree, f, made[f.Folder]); note == "" {
				note = said
			}
		}
		if err != nil {
			d.loaded.Store(before) // only what was saved counts
		}
		switch {
		case err == nil:
			b.countTree(d, func(s *protocol.DriveSaved) { s.Files++ })
		case ctx.Err() != nil:
			return made[0], note, err
		case errors.Is(err, errChanged), errors.Is(err, taildrive.ErrNotFile):
			b.countTree(d, func(s *protocol.DriveSaved) { s.Skipped++ })
		case onlyThisFile(err):
			failed++
			if first == nil {
				first = err
			}
			b.countTree(d, func(s *protocol.DriveSaved) { s.Failed++ })
		default:
			return made[0], note, err
		}
		// Small files are faster than copyBody's clock.
		if now := time.Now(); now.Sub(shown) >= time.Second {
			shown = now
			b.cfg.Changed()
		}
	}
	if first != nil {
		return made[0], note, fmt.Errorf("%d files could not be downloaded, the first one because: %w", failed, first)
	}
	return made[0], note, nil
}

func (b *Box) loadInTree(ctx context.Context, d *download, tree *taildrive.Tree, f taildrive.File, folder string) (note string, err error) {
	path := append(slices.Clone(d.Path), tree.Inside(f.Folder)...)
	body, size, err := b.cfg.Open(ctx, append(path, f.Name))
	if err != nil {
		return "", err
	}
	defer body.Close()
	if size >= 0 && size != f.Size {
		return "", errChanged
	}
	// One byte more shows that there is more than the user has agreed to.
	_, note, err = b.saveBody(ctx, d, io.LimitReader(body, f.Size+1), f.Size, folder, f.Name)
	return note, err
}

// onlyThisFile says that the next file may work.
func onlyThisFile(err error) bool {
	var p *taildrive.Problem
	return errors.As(err, &p) && (p.Code == protocol.DriveDenied || p.Code == protocol.DriveNotFound)
}

// newFolder makes a folder that was not there. It never uses another one, so
// nothing can lead out of it.
func newFolder(parent, name string) (string, error) {
	for n := 0; ; n++ {
		path := filepath.Join(parent, numberedFolder(name, n))
		if err := os.Mkdir(path, 0o755); err == nil {
			return path, nil
		} else if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
}

// numberedFolder is numbered for a folder, which has no extension: "1.5" and
// then "1.5 (1)".
func numberedFolder(name string, n int) string {
	if n == 0 {
		return name
	}
	number := " (" + strconv.Itoa(n) + ")"
	return cut(name, maxName-len(number)) + number
}
