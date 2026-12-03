package tunwin

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Security is who owns an object of Windows (a file, a folder or a pipe)
// and who may do what with it.
type Security struct {
	Owner  string // a SID
	NoDACL bool   // then everybody may do everything
	ACEs   []ACE
}

// ACE is one entry of an access list.
type ACE struct {
	Allow       bool   // a denying entry can only take rights away
	SID         string // whom it is for
	Mask        uint32 // the rights
	InheritOnly bool   // it is for what is made in the folder, not for the folder
}

// Rights of files, folders and pipes. Some bits have two names.
const (
	rightAddFile     = 0x2 // a folder; for a file, writing it
	rightAddFolder   = 0x4 // a folder; for a file, appending; for a pipe, serving it
	rightWriteEA     = 0x10
	rightDeleteChild = 0x40
	rightWriteAttrs  = 0x100
	rightDelete      = 0x10000
	rightWriteDAC    = 0x40000
	rightWriteOwner  = 0x80000
	rightGenericAll  = 0x10000000
	rightGenericWr   = 0x40000000

	// replace is what lets someone put another object in its place or give
	// themselves more rights.
	replace = rightDelete | rightDeleteChild | rightWriteDAC | rightWriteOwner | rightGenericAll
	// change is every right that changes the object or what is in it.
	change = replace | rightAddFile | rightAddFolder | rightWriteEA | rightWriteAttrs | rightGenericWr
)

// The accounts that already have all rights on the computer.
const (
	sidSystem           = "S-1-5-18"
	sidAdministrators   = "S-1-5-32-544"
	sidTrustedInstaller = "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"
)

func trusted(sid string) bool {
	return sid == sidSystem || sid == sidAdministrators || sid == sidTrustedInstaller
}

// check returns an error if someone who is not an administrator owns the
// object or has one of the forbidden rights on it.
func (s Security) check(forbidden uint32) error {
	if !trusted(s.Owner) {
		return fmt.Errorf("its owner is %s, not the system or the administrators, and an owner can change the access to it", orNone(s.Owner))
	}
	if s.NoDACL {
		return errors.New("it has no access list, so every user may change it")
	}
	for _, a := range s.ACEs {
		if a.Allow && !a.InheritOnly && !trusted(a.SID) && a.Mask&forbidden != 0 {
			return fmt.Errorf("%s, who is not an administrator, may change it (rights 0x%x)", orNone(a.SID), a.Mask&forbidden)
		}
	}
	return nil
}

func orNone(sid string) string {
	if sid == "" {
		return "nobody"
	}
	return sid
}

// levels splits the full path of a local file into the folders above it and
// itself: C:\, C:\a, C:\a\b.exe. A path that Windows could read as another
// one is refused.
func levels(path string) ([]string, error) {
	bad := func(why string) ([]string, error) {
		return nil, fmt.Errorf("%q %s", path, why)
	}
	if len(path) < 4 || path[1] != ':' || path[2] != '\\' || !letter(path[0]) {
		return bad("is not a full path on a local drive, such as C:\\Program Files\\TailSocks\\tailscaled.exe")
	}
	out := []string{path[:3]}
	for _, part := range strings.Split(path[3:], `\`) {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, `/:*?"<>|`) || strings.TrimRight(part, " .") != part {
			return bad("has a part that Windows reads differently than it is written")
		}
		last := out[len(out)-1]
		if !strings.HasSuffix(last, `\`) {
			last += `\`
		}
		out = append(out, last+part)
	}
	return out, nil
}

func letter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// checkChain checks that only administrators can change the object at path,
// or put another one in its place. The last strict levels, the object and
// the folders next above it, must not be changeable in any way: a new file in
// the folder of a program can be a DLL that it loads. For the folders further
// up it is enough that nobody can replace or rename what is in them. C:\ and
// ProgramData let every user add folders, and that must not count.
func checkChain(path string, strict int, read func(string) (Security, error)) error {
	all, err := levels(path)
	if err != nil {
		return err
	}
	for i, level := range all {
		sec, err := read(level)
		if err != nil {
			return fmt.Errorf("the access to %s cannot be read: %w", level, err)
		}
		forbidden := uint32(replace)
		if i >= len(all)-strict {
			forbidden = change
		}
		if err := sec.check(forbidden); err != nil {
			return fmt.Errorf("%s: %w", level, err)
		}
	}
	return nil
}

// prepareDir makes the service's folder and the one above it, if they are
// missing. create must give a new folder our own access at once, and leave one
// that is there alone. Every user may make folders in ProgramData, so one
// could have made ours first: its files say who the owner of TUN is and
// which process the service may end.
//
// Each folder is checked after create, so also one that someone made just
// before. Nothing is made in the upper one until it has passed the same check
// that it has as a part of the lower one. Then only administrators can change
// it, so nobody else can get in between. The last check is the whole one.
func prepareDir(dir string, create func(string) error, read func(string) (Security, error)) error {
	all, err := levels(dir)
	if err != nil {
		return checkDir(dir, 2, read) // it says the same
	}
	for i, d := range all[len(all)-2:] {
		if err := create(d); err != nil {
			return fmt.Errorf("%s: %w", d, err)
		}
		if err := checkDir(d, i+1, read); err != nil {
			return err
		}
	}
	return nil
}

func checkDir(dir string, strict int, read func(string) (Security, error)) error {
	if err := checkChain(dir, strict, read); err != nil {
		return fmt.Errorf("the TUN service's folder must be one that only administrators can change: %w", err)
	}
	return nil
}

// PipeSDDL is the access to the service's pipe. Every user of this computer
// may connect, send a request and read the answer; what a request may do is
// decided per connection, by the caller's SID (Q26). Only the system and the
// administrators may serve the pipe: a user's rights leave out the one that
// makes another instance of it (0x4), which "write" would include.
const PipeSDDL = "O:BAG:BAD:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x12008b;;;AU)"

// AdminPipeSDDL is the access to AdminPipe: nobody else may even connect.
const AdminPipeSDDL = "O:BAG:BAD:P(A;;GA;;;SY)(A;;GA;;;BA)"

// ClientAccess is what a client asks the pipe for: reading, and writing data
// only. Asking for all of "write" is refused by PipeSDDL.
const ClientAccess = 0x80000000 | rightAddFile // GENERIC_READ | FILE_WRITE_DATA

// checkPipe is the client's check that the pipe is the service's: only an
// administrator can have made it, and nobody else can serve an instance of
// it or change who can. The owner alone would not say that.
func checkPipe(s Security) error {
	if err := onlyAdminsServe(s); err != nil {
		return fmt.Errorf("this is not the TUN service's pipe: %w", err)
	}
	return nil
}

// checkDaemonPipe is the same for the pipe of our tailscaled. Patch 99c gives
// users no right to serve instances of it. The prefix of its name, which
// upstream's client trusts, does not stop them: in a Windows VM another user
// without an administrator's rights served one (the VM test kit (not published)). So a
// tailscaled without that patch is refused, and nothing is sent to it.
func checkDaemonPipe(s Security) error {
	if err := onlyAdminsServe(s); err != nil {
		return fmt.Errorf("this is not the pipe of TUN's tailscaled, or it is not safe: %w", err)
	}
	return nil
}

func onlyAdminsServe(s Security) error {
	if s.Owner == sidTrustedInstaller {
		s.Owner = "" // it owns Windows' own files, never a pipe of ours
	}
	return s.check(rightAddFolder | rightDelete | rightWriteDAC | rightWriteOwner | rightGenericAll | rightGenericWr)
}

// CheckUserSID accepts the SID of a user account, local, of a domain or of
// Entra ID, in the form that Windows prints. The owner of TUN must be a
// person's account: a group or the system never matches a caller.
func CheckUserSID(id string) error {
	bad := fmt.Errorf("%.80q is not a user's SID, such as S-1-5-21-1111111111-2222222222-3333333333-1001 (see: whoami /user)", id)
	parts := strings.Split(id, "-")
	if len(parts) != 8 || parts[0] != "S" || parts[1] != "1" {
		return bad
	}
	for _, p := range parts[2:] {
		n, err := strconv.ParseUint(p, 10, 32)
		if err != nil || strconv.FormatUint(n, 10) != p {
			return bad
		}
	}
	if !(parts[2] == "5" && parts[3] == "21") && !(parts[2] == "12" && parts[3] == "1") {
		return bad
	}
	return nil
}

// peer decides what a caller is from the facts of its token.
//   - anonymous: the client hid who it is, or Windows could not tell.
//   - admin: the token itself is a member of the administrators now. For an
//     administrator's ordinary programs it is not: they must ask for the
//     rights first (UAC). That a user could get them does not count.
func peer(sid string, anonymous, admin bool) (id string, isAdmin bool, err error) {
	const sidAnonymous = "S-1-5-7"
	if anonymous || sid == "" || sid == sidAnonymous {
		return "", false, errors.New("the caller did not let Windows say who it is")
	}
	return sid, admin, nil
}
