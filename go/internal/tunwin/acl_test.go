package tunwin

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
)

const (
	sidUsers        = "S-1-5-32-545"
	sidAuthUsers    = "S-1-5-11"
	sidCreatorOwner = "S-1-3-0"
	sidAnn          = "S-1-5-21-1111111111-2222222222-3333333333-1001"
	sidBen          = "S-1-5-21-1111111111-2222222222-3333333333-1002"

	readExecute = 0x1200a9
	modify      = 0x1301bf
	fullControl = 0x1f01ff
)

func allow(sid string, mask uint32) ACE { return ACE{Allow: true, SID: sid, Mask: mask} }

// These are the access lists of a fresh Windows 11, as icacls prints them.
var (
	admins       = []ACE{allow(sidSystem, fullControl), allow(sidAdministrators, fullControl)}
	driveC       = Security{Owner: sidTrustedInstaller, ACEs: append(slices.Clone(admins), allow(sidUsers, readExecute), allow(sidAuthUsers, rightAddFolder), ACE{Allow: true, SID: sidAuthUsers, Mask: modify, InheritOnly: true})}
	programFiles = Security{Owner: sidTrustedInstaller, ACEs: append(slices.Clone(admins), allow(sidTrustedInstaller, fullControl), allow(sidUsers, readExecute), ACE{Allow: true, SID: sidCreatorOwner, Mask: rightGenericAll, InheritOnly: true})}
	installed    = Security{Owner: sidAdministrators, ACEs: append(slices.Clone(admins), allow(sidUsers, readExecute))}
	programData  = Security{Owner: sidSystem, ACEs: append(slices.Clone(admins), allow(sidUsers, readExecute), allow(sidUsers, rightAddFile|rightAddFolder|rightWriteEA|rightWriteAttrs), ACE{Allow: true, SID: sidCreatorOwner, Mask: rightGenericAll, InheritOnly: true})}
	adminsOnly   = Security{Owner: sidAdministrators, ACEs: admins}
	// What a folder gets that a user makes in C:\ or in ProgramData.
	userMade = Security{Owner: sidAnn, ACEs: append(slices.Clone(admins), allow(sidAnn, fullControl), allow(sidUsers, readExecute))}
	// What an administrator's new folder in C:\ inherits.
	inC = Security{Owner: sidAdministrators, ACEs: append(slices.Clone(admins), allow(sidUsers, readExecute), allow(sidAuthUsers, modify))}
)

const (
	exe      = `C:\Program Files\TailSocks\tailscaled.exe`
	stateDir = `C:\ProgramData\TailSocks\Service`
)

func disk(more map[string]Security) func(string) (Security, error) {
	files := map[string]Security{
		`C:\`:                           driveC,
		`C:\Program Files`:              programFiles,
		`C:\Program Files\TailSocks`:    installed,
		exe:                             installed,
		`C:\ProgramData`:                programData,
		`C:\ProgramData\TailSocks`:      adminsOnly,
		stateDir:                        adminsOnly,
		`C:\Tools`:                      inC,
		`C:\Tools\tailscaled.exe`:       inC,
		`C:\Users`:                      installed,
		`C:\Users\ann`:                  userMade,
		`C:\Users\ann\tailscaled.exe`:   userMade,
		`C:\Program Files\TailSocks\v2`: installed,
	}
	for path, s := range more {
		files[path] = s
	}
	return func(path string) (Security, error) {
		s, ok := files[path]
		if !ok {
			return s, fs.ErrNotExist
		}
		return s, nil
	}
}

func TestCheckChain(t *testing.T) {
	writable := installed
	writable.ACEs = append(slices.Clone(installed.ACEs), allow(sidUsers, rightAddFile))
	renamable := installed
	renamable.ACEs = append(slices.Clone(installed.ACEs), allow(sidBen, rightDelete))
	denied := installed
	denied.ACEs = append(slices.Clone(installed.ACEs), ACE{SID: sidUsers, Mask: fullControl})
	for _, c := range []struct {
		name, path string
		strict     int
		more       map[string]Security
		want       string // a part of the error, or empty
	}{
		{"an installed program", exe, 2, nil, ""},
		{"the service's folder", stateDir, 2, nil, ""},
		{"a denying entry gives no rights", exe, 2, map[string]Security{exe: denied}, ""},
		{"a user's own folder", `C:\Users\ann\tailscaled.exe`, 2, nil, `C:\Users\ann: its owner is ` + sidAnn},
		{"an administrator's folder in C:", `C:\Tools\tailscaled.exe`, 2, nil, `C:\Tools: ` + sidAuthUsers + ", who is not an administrator"},
		{"a file that users can write", exe, 2, map[string]Security{exe: writable}, exe + ": " + sidUsers},
		{"a folder that users can add a DLL to", exe, 2, map[string]Security{`C:\Program Files\TailSocks`: writable}, `C:\Program Files\TailSocks: ` + sidUsers},
		// Further up, adding is harmless, but replacing is not.
		{"a folder further up that users can add to", `C:\Program Files\TailSocks\v2\tailscaled.exe`, 2,
			map[string]Security{`C:\Program Files\TailSocks`: writable, `C:\Program Files\TailSocks\v2\tailscaled.exe`: installed}, ""},
		{"a folder further up that a user can rename", exe, 2, map[string]Security{`C:\Program Files`: renamable}, `C:\Program Files: ` + sidBen},
		{"a folder that a user made first in ProgramData", stateDir, 2, map[string]Security{`C:\ProgramData\TailSocks`: userMade}, `C:\ProgramData\TailSocks: its owner is ` + sidAnn},
		{"a user's rights only on the service's folder", stateDir, 2, map[string]Security{stateDir: writable}, stateDir + ": " + sidUsers},
		{"no access list", exe, 2, map[string]Security{exe: {Owner: sidSystem, NoDACL: true}}, "no access list"},
		{"no owner", exe, 2, map[string]Security{exe: {ACEs: admins}}, "its owner is nobody"},
		{"a missing file", `C:\Program Files\TailSocks\gone.exe`, 2, nil, "cannot be read"},
		{"a network path", `\\server\share\tailscaled.exe`, 2, nil, "not a full path on a local drive"},
		{"a relative path", `tailscaled.exe`, 2, nil, "not a full path"},
		{"a path with ..", `C:\Program Files\TailSocks\..\..\Users\ann\tailscaled.exe`, 2, nil, "reads differently"},
		{"a path with a stream", `C:\Program Files\TailSocks\tailscaled.exe:evil`, 2, nil, "reads differently"},
		{"a name with a dot at its end", `C:\Program Files\TailSocks.\tailscaled.exe`, 2, nil, "reads differently"},
		{"forward slashes", `C:/Program Files/TailSocks/tailscaled.exe`, 2, nil, "not a full path"},
	} {
		err := checkChain(c.path, c.strict, disk(c.more))
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}

func TestLevels(t *testing.T) {
	got, err := levels(`C:\Program Files\TailSocks\tailscaled.exe`)
	want := []string{`C:\`, `C:\Program Files`, `C:\Program Files\TailSocks`, `C:\Program Files\TailSocks\tailscaled.exe`}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("levels = %q, %v", got, err)
	}
}

// pipeSecurity is what Windows makes of PipeSDDL.
func pipeSecurity() Security {
	return Security{Owner: sidAdministrators, ACEs: []ACE{allow(sidSystem, fullControl), allow(sidAdministrators, fullControl), allow(sidAuthUsers, 0x12008b)}}
}

// Users may write to the pipe of tailscaled, but not serve it: that right is a
// part of "write", which upstream gives them.
func TestCheckDaemonPipe(t *testing.T) {
	daemon := func(owner string, users uint32) Security {
		return Security{Owner: owner, ACEs: []ACE{allow(sidUsers, users), allow(sidSystem, 0x12019f), allow(sidAdministrators, 0x12019f)}}
	}
	for _, owner := range []string{sidAdministrators, sidSystem} {
		if err := checkDaemonPipe(daemon(owner, 0x12008b)); err != nil {
			t.Errorf("%s: %v", owner, err)
		}
	}
	for what, users := range map[string]uint32{
		"upstream's":           0x12019f,
		"only to serve it":     rightAddFolder,
		"not mapped":           rightGenericWr,
		"to change the access": 0x12008b | rightWriteDAC,
	} {
		if err := checkDaemonPipe(daemon(sidSystem, users)); err == nil || !strings.Contains(err.Error(), sidUsers) {
			t.Errorf("%s: err = %v", what, err)
		}
	}
	for _, owner := range []string{sidBen, sidTrustedInstaller, ""} {
		if err := checkDaemonPipe(daemon(owner, 0x12008b)); err == nil || !strings.Contains(err.Error(), "its owner is") {
			t.Errorf("%q: err = %v", owner, err)
		}
	}
	if err := checkDaemonPipe(Security{Owner: sidSystem, NoDACL: true}); err == nil {
		t.Error("a pipe without an access list is accepted")
	}
}

func TestCheckPipe(t *testing.T) {
	if err := checkPipe(pipeSecurity()); err != nil {
		t.Fatal(err)
	}
	// "Write" as upstream's pipe gives it includes serving the pipe.
	const genericWriteOfAFile = 0x120116
	for name, change := range map[string]func(*Security){
		"another user made it":            func(s *Security) { s.Owner = sidBen },
		"TrustedInstaller owns no pipe":   func(s *Security) { s.Owner = sidTrustedInstaller },
		"users may serve it":              func(s *Security) { s.ACEs[2].Mask |= genericWriteOfAFile },
		"a user may change the access":    func(s *Security) { s.ACEs = append(s.ACEs, allow(sidBen, rightWriteDAC)) },
		"everybody may do everything":     func(s *Security) { s.NoDACL = true },
		"a user has all rights, unmapped": func(s *Security) { s.ACEs = append(s.ACEs, allow(sidBen, rightGenericAll)) },
	} {
		s := pipeSecurity()
		s.ACEs = slices.Clone(s.ACEs)
		change(&s)
		if err := checkPipe(s); err == nil || !strings.Contains(err.Error(), "not the TUN service's pipe") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	// What a client asks for is within what a user gets, and what a user
	// gets does not let them serve the pipe.
	const genericRead = 0x120089
	user := pipeSecurity().ACEs[2].Mask
	if asks := uint32(genericRead | rightAddFile); asks&^user != 0 {
		t.Errorf("a client asks for 0x%x more than PipeSDDL gives", asks&^user)
	}
	if user&rightAddFolder != 0 || !strings.Contains(PipeSDDL, "(A;;0x12008b;;;AU)") {
		t.Error("PipeSDDL lets users serve the pipe, or the test has another mask than it")
	}
	if ClientAccess != 0x80000002 {
		t.Errorf("ClientAccess = 0x%x", uint32(ClientAccess))
	}
}

func TestCheckUserSID(t *testing.T) {
	for _, ok := range []string{sidAnn, "S-1-12-1-1111111111-2222222222-3333333333-4000000000", "S-1-5-21-1-2-3-500"} {
		if err := CheckUserSID(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"", "1000", "ann", sidSystem, sidAdministrators, "S-1-1-0", "S-1-5-7",
		sidAnn + "-1", "S-1-5-21-1111111111-2222222222-3333333333", "S-1-5-21-1-2-3-01", "S-1-5-21-1-2-3-4294967296",
		"S-1-5-21-1-2-3--1", "s-1-5-21-1-2-3-4", "S-1-5-21-1-2-3-4 ", `S-1-5-21-1-2-3-..\x`, "S-1-5-32-1-2-3-4",
	} {
		if err := CheckUserSID(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestPeer(t *testing.T) {
	if id, admin, err := peer(sidAnn, false, false); err != nil || id != sidAnn || admin {
		t.Errorf("a user: %q %v %v", id, admin, err)
	}
	if id, admin, err := peer(sidAnn, false, true); err != nil || id != sidAnn || !admin {
		t.Errorf("an administrator with the rights on: %q %v %v", id, admin, err)
	}
	for _, c := range []struct {
		sid  string
		anon bool
	}{{"", false}, {"S-1-5-7", false}, {sidAnn, true}} {
		if _, _, err := peer(c.sid, c.anon, true); err == nil {
			t.Errorf("%+v was accepted", c)
		}
	}
}
