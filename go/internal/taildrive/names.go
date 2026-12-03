package taildrive

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// ErrPath is wrapped by errors about a path that cannot be asked for.
var ErrPath = errors.New("this name cannot be used")

// maxName is more than any usual file system can have.
const maxName = 1024

// usable reports whether an entry with this name can be asked for. Other
// devices choose the names.
func usable(name string) bool {
	switch {
	case name == "", len(name) > maxName, !utf8.ValidString(name), strings.ContainsAny(name, "/\x00"):
		return false
	case strings.HasSuffix(name, "."):
		// tailscaled cuts the dots off the end of a path, so this would be
		// another file. "." and ".." end like this too.
		return false
	}
	return true
}

// CheckPath makes sure that a path only goes down.
func CheckPath(path []string) error {
	for _, name := range path {
		if !usable(name) {
			return fmt.Errorf("%w: %.80q", ErrPath, name)
		}
	}
	return nil
}

// compare orders the folders before the files, and names as a person does:
// "2" comes before "10". Only the same entry is equal, so a page can begin
// after any entry, also if that is gone meanwhile.
func compare(a, b protocol.DriveEntry) int {
	if a.Folder != b.Folder {
		if a.Folder {
			return -1
		}
		return 1
	}
	return cmp.Or(natural(a.Name, b.Name), strings.Compare(a.Name, b.Name))
}

func natural(a, b string) int {
	for a != "" && b != "" {
		if x, y := digits(a), digits(b); x > 0 && y > 0 {
			// A longer number is larger, however long it is.
			n, m := strings.TrimLeft(a[:x], "0"), strings.TrimLeft(b[:y], "0")
			if c := cmp.Or(cmp.Compare(len(n), len(m)), strings.Compare(n, m)); c != 0 {
				return c
			}
			a, b = a[x:], b[y:]
			continue
		}
		r, x := utf8.DecodeRuneInString(a)
		s, y := utf8.DecodeRuneInString(b)
		if c := cmp.Compare(unicode.ToLower(r), unicode.ToLower(s)); c != 0 {
			return c
		}
		a, b = a[x:], b[y:]
	}
	return cmp.Compare(len(a), len(b))
}

// digits counts the digits that s begins with.
func digits(s string) int {
	return len(s) - len(strings.TrimLeft(s, "0123456789"))
}
