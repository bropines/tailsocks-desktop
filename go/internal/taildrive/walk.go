package taildrive

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// A whole folder, as Android's core/TaildriveDownloadPlan.kt (commit
// c2224f4be8167e51864d451da36895bbd815b58b) walks it. Android has no limits.
//
// WebDAV does not tell links from what they lead to: the other device follows
// them. So a link that leads to a folder above it has no end, and only these
// limits stop it.
const (
	MaxDepth         = 20 // of folders in the folder
	MaxEntries       = 5000
	MaxSize    int64 = 100 << 30

	walkers = 4 // requests at a time, as on Android
)

// Limits are those of every walk.
var Limits = protocol.DriveLimits{Depth: MaxDepth, Entries: MaxEntries, Size: MaxSize}

// Folder is one in a Tree.
type Folder struct {
	Name   string
	Parent int // its place in Folders, which is before this one
	depth  int
}

// File is one in a Tree. Its size is known.
type File struct {
	Name   string
	Folder int // its place in Folders
	Size   int64
}

// Tree is what is in a folder. The first one in Folders is the folder itself.
type Tree struct {
	Folders []Folder
	Files   []File
	Size    int64
	// Skipped entries have a name that cannot be used, or no size.
	Skipped int
	// Unlisted folders are in Folders, but what is in them is not known.
	Unlisted int
	// Over is the limit that is exceeded, one of protocol.DriveOver..., or "".
	// With one, the rest is only what was found until then.
	Over string
}

// Counts is what the user is asked about.
func (t *Tree) Counts() protocol.DriveTree {
	return protocol.DriveTree{
		Files: len(t.Files), Folders: len(t.Folders), Size: t.Size, Skipped: t.Skipped, Unlisted: t.Unlisted,
	}
}

// Inside is the way from the folder itself to one of the folders in it.
func (t *Tree) Inside(folder int) []string {
	names := []string{}
	for ; folder > 0; folder = t.Folders[folder].Parent {
		names = append(names, t.Folders[folder].Name)
	}
	slices.Reverse(names)
	return names
}

// Walk lists a folder and all folders in it, one request for each, and reads
// no files.
func (c Client) Walk(ctx context.Context, root, path []string) (*Tree, error) {
	if len(path) == 0 {
		return nil, ErrPath
	}
	t := &Tree{Folders: []Folder{{Name: path[len(path)-1], Parent: -1}}}
	for first := 0; first < len(t.Folders); {
		count := min(walkers, len(t.Folders)-first)
		lists, errs := make([]protocol.DriveList, count), make([]error, count)
		var work sync.WaitGroup
		for n := range count {
			at := append(slices.Clone(path), t.Inside(first+n)...)
			work.Go(func() { lists[n], errs[n] = c.List(ctx, root, at, nil, MaxEntries) })
		}
		work.Wait()
		for n := range count {
			if err := t.add(first+n, lists[n], errs[n]); err != nil {
				return nil, err
			}
			if t.Over != "" {
				return t, nil
			}
		}
		first += count
	}
	return t, nil
}

func (t *Tree) add(folder int, l protocol.DriveList, err error) error {
	if err != nil {
		if folder > 0 && refused(err) {
			t.Unlisted++
			return nil
		}
		return err
	}
	t.Skipped += l.Skipped
	if l.More {
		t.Over = protocol.DriveOverEntries
		return nil
	}
	depth := t.Folders[folder].depth + 1
	for _, e := range l.Entries {
		switch {
		case e.Folder && depth > MaxDepth:
			t.Over = protocol.DriveOverDepth
		case e.Folder:
			t.Folders = append(t.Folders, Folder{Name: e.Name, Parent: folder, depth: depth})
		case e.Size < 0:
			t.Skipped++
		case e.Size > MaxSize-t.Size: // the sum could be too large for an int64
			t.Over = protocol.DriveOverSize
		default:
			t.Files = append(t.Files, File{Name: e.Name, Folder: folder, Size: e.Size})
			t.Size += e.Size
		}
		if len(t.Files)+len(t.Folders) > MaxEntries {
			t.Over = protocol.DriveOverEntries
		}
		if t.Over != "" {
			return nil
		}
	}
	return nil
}

// refused is about one folder. Any other error would also be the next one's.
func refused(err error) bool {
	var p *Problem
	if !errors.As(err, &p) {
		return false
	}
	switch p.Code {
	case protocol.DriveDenied, protocol.DriveNotFound, protocol.DriveUnreachable, protocol.DriveTooLarge:
		return true
	}
	return false
}
