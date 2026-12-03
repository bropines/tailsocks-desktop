package sharedfs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// kept is a folder of which nothing is served. It is the one that its path
// led to first, also if the path leads somewhere else later: a link on the way
// can change, and the folder still has the keys.
type kept struct {
	path string
	// Where it is and what it is. fi is nil until it was there.
	real string
	fi   os.FileInfo
}

func (f *kept) find() error {
	real, err := realName(f.path)
	if err != nil {
		return err
	}
	fi, err := os.Stat(real)
	if err != nil {
		return err
	}
	if err := hasID(real, fi); err != nil {
		return err
	}
	f.real, f.fi = real, fi
	return nil
}

// hasID makes sure that fi stays the same. On Windows it can still have to
// read its ID, and would do so later from what is at the path then.
func hasID(path string, fi os.FileInfo) error {
	if !os.SameFile(fi, fi) {
		return fmt.Errorf("%s: the system does not say what it is", path)
	}
	return nil
}

// folders returns what is kept now. If it is not certain where one of them
// is, nothing can be compared, and that is the error. One that was never there
// is looked for each time, as another TailSocks can make it.
func (k *Keep) folders() (all []kept, err error) {
	k.keptMu.Lock()
	defer k.keptMu.Unlock()
	for n := range k.kept {
		f := &k.kept[n]
		if f.fi == nil {
			err := f.find()
			if n > 0 && errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			k.mu.Lock()
			k.found++
			clear(k.seen) // what was outside may be in it
			k.mu.Unlock()
		}
		if fi, err := os.Stat(f.real); err != nil || !os.SameFile(fi, f.fi) {
			return nil, errors.Join(fmt.Errorf("%s: %w", f.real, errMoved), err)
		}
		all = append(all, *f)
	}
	return all, nil
}

func same(fi os.FileInfo, all []kept) bool {
	for _, other := range all {
		if os.SameFile(fi, other.fi) {
			return true
		}
	}
	return false
}

// anyIn says whether one of these is in a folder, at any depth.
func anyIn(folder os.FileInfo, all []kept) (bool, error) {
	for _, f := range all {
		in, err := above(f.real, func(fi os.FileInfo) bool { return os.SameFile(fi, folder) })
		if in || err != nil {
			return in, err
		}
	}
	return false, nil
}

// links returns the links on the way to the kept folders. If one was moved,
// the next start would not find its folder, and TailSocks would make another.
func (k *Keep) links() (all []kept, err error) {
	for _, path := range k.paths {
		links, err := linksTo(path)
		if err != nil {
			return nil, err
		}
		all = append(all, links...)
	}
	return all, nil
}

// holdsLink says whether this is one of the links, or has one inside.
func (k *Keep) holdsLink(fi os.FileInfo) (bool, error) {
	links, err := k.links()
	if err != nil || same(fi, links) {
		return err == nil, err
	}
	return anyIn(fi, links)
}

const mostLinks = 255

// linksTo returns the links on the way to a path, as far as that is there. Its
// end can also be one.
func linksTo(path string) (links []kept, err error) {
	const sep = string(filepath.Separator)
	split := func(path string) []string {
		return strings.Split(filepath.FromSlash(path[len(filepath.VolumeName(path)):]), sep)
	}
	at := filepath.VolumeName(path) + sep // without links
	for rest := split(path); len(rest) > 0; {
		name := rest[0]
		rest = rest[1:]
		switch name {
		case "", ".":
			continue
		case "..":
			at = filepath.Dir(at)
			continue
		}
		next := filepath.Join(at, name)
		fi, err := os.Lstat(next)
		if errors.Is(err, fs.ErrNotExist) {
			return links, nil
		}
		if err != nil {
			return nil, err
		}
		to, err := "", error(nil)
		if mayBeLink(fi) {
			to, err = os.Readlink(next)
			if err != nil && fi.Mode()&fs.ModeSymlink != 0 {
				return nil, err
			}
		}
		if to == "" { // Windows also has special folders that are no links
			at = next
			continue
		}
		if err := hasID(next, fi); err != nil {
			return nil, err
		}
		links = append(links, kept{real: next, fi: fi})
		if len(links) > mostLinks {
			return nil, fmt.Errorf("%s: too many links", path)
		}
		switch {
		case filepath.VolumeName(to) != "":
			at = filepath.VolumeName(to) + sep
		case os.IsPathSeparator(to[0]): // on Windows, on the same volume
			at = filepath.VolumeName(at) + sep
		}
		rest = append(split(to), rest...)
	}
	return links, nil
}

// mayBeLink is also true for the junctions of Windows.
func mayBeLink(fi os.FileInfo) bool { return fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 }
