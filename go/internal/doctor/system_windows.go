package doctor

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
	"tailscale.com/net/netstat"
)

// openFiles looks at the data folder, the accounts and their folders: the
// files in them get their access lists from there.
func openFiles(root string) (open, foreign []string, err error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, nil, err
	}
	owners := []*windows.SID{user.User.Sid}
	var everyone []*windows.SID
	for _, t := range []windows.WELL_KNOWN_SID_TYPE{windows.WinBuiltinAdministratorsSid, windows.WinLocalSystemSid} {
		sid, err := windows.CreateWellKnownSid(t)
		if err != nil {
			return nil, nil, err
		}
		owners = append(owners, sid) // administrators can open everything anyway
	}
	for _, t := range []windows.WELL_KNOWN_SID_TYPE{
		windows.WinWorldSid, windows.WinAuthenticatedUserSid, windows.WinBuiltinUsersSid, windows.WinInteractiveSid,
	} {
		sid, err := windows.CreateWellKnownSid(t)
		if err != nil {
			return nil, nil, err
		}
		everyone = append(everyone, sid)
	}
	paths, err := filepath.Glob(filepath.Join(root, "accounts", "*"))
	if err != nil {
		return nil, nil, err
	}
	for _, path := range append([]string{root, filepath.Join(root, "accounts"), filepath.Join(root, "accounts.json")}, paths...) {
		sd, e := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
			windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
		if errors.Is(e, fs.ErrNotExist) && path != root {
			continue // there are no accounts yet, or one has just gone
		}
		if e != nil {
			err = errors.Join(err, e)
			continue
		}
		owner, _, e := sd.Owner()
		if e != nil || owner == nil {
			err = errors.Join(err, errors.New("a file has no known owner"), e)
		} else if !contains(owners, owner) {
			foreign = append(foreign, path)
		}
		isOpen, e := allows(sd, everyone)
		err = errors.Join(err, e)
		if isOpen {
			open = append(open, path)
		}
	}
	return open, foreign, err
}

func contains(list []*windows.SID, sid *windows.SID) bool {
	for _, s := range list {
		if s.Equals(sid) {
			return true
		}
	}
	return false
}

// allows says whether an entry of the access list lets one of them read. It
// does not know entries of special kinds, and ignores the ones that deny.
func allows(sd *windows.SECURITY_DESCRIPTOR, who []*windows.SID) (bool, error) {
	dacl, _, err := sd.DACL()
	if errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) || err == nil && dacl == nil {
		return true, nil // without a list everybody may do everything
	}
	if err != nil {
		return false, err
	}
	const (
		deny = 1 // ACCESS_DENIED_ACE_TYPE
		read = windows.FILE_READ_DATA | windows.GENERIC_READ | windows.GENERIC_ALL
	)
	var strange error
	for n := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, n, &ace); err != nil {
			return false, err
		}
		switch {
		case ace.Header.AceType == deny:
		case ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE:
			strange = errors.New("an access list has an entry of a special kind")
		case ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0:
		case uint32(ace.Mask)&uint32(read) != 0 && contains(who, (*windows.SID)(unsafe.Pointer(&ace.SidStart))):
			return true, nil
		}
	}
	return false, strange
}

// canWrite asks for a handle that could make a file, and closes it again.
func canWrite(dir string) (bool, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return false, err
	}
	const addFile = windows.FILE_WRITE_DATA // for a folder it is FILE_ADD_FILE
	h, err := windows.CreateFile(p, addFile, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_WRITE_PROTECT) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, windows.CloseHandle(h)
}

func freeSpace(path string) (free uint64, err error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	err = windows.GetDiskFreeSpaceEx(p, &free, nil, nil)
	return free, err
}

// network returns the kind of a network folder, or "" for a local disk.
func network(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(filepath.VolumeName(path) + `\`)
	if err != nil {
		return "", err
	}
	switch windows.GetDriveType(p) {
	case windows.DRIVE_REMOTE:
		return filepath.VolumeName(path), nil
	case windows.DRIVE_UNKNOWN, windows.DRIVE_NO_ROOT_DIR:
		return "", errors.New("Windows does not know the kind of this disk")
	}
	return "", nil
}

func processes() (list []process, err error) {
	h, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(h, &e); err == nil; err = windows.Process32Next(h, &e) {
		list = append(list, process{int(e.ProcessID), windows.UTF16ToString(e.ExeFile[:])})
	}
	if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		err = nil
	}
	return list, err
}

func listeners(context.Context) (all []listener, complete bool, err error) {
	table, err := netstat.Get()
	if err != nil {
		return nil, false, err
	}
	names := map[int]string{}
	list, _ := processes() // without it there are only the PIDs
	for _, p := range list {
		names[p.pid] = p.name
	}
	for _, e := range table.Entries {
		if e.State == "LISTEN" {
			all = append(all, listener{e.Local.Addr(), int(e.Local.Port()), e.Pid, names[e.Pid]})
		}
	}
	if len(all) == 0 { // Windows itself always has some
		return nil, false, errors.New("the system's list of ports is empty")
	}
	return all, true, nil
}

func installed() (found []string, err error) {
	for _, folder := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramW6432"), os.Getenv("ProgramFiles(x86)")} {
		path := filepath.Join(folder, "Tailscale", "tailscaled.exe")
		if folder == "" || len(found) > 0 {
			continue
		}
		if _, e := os.Lstat(path); e == nil {
			found = append(found, path)
		} else if !errors.Is(e, fs.ErrNotExist) {
			err = errors.Join(err, e)
		}
	}
	has, e := service("Tailscale")
	if has {
		found = append(found, "the Windows service Tailscale")
	}
	return found, errors.Join(err, e)
}

// service says whether there is such a service. It asks for no more rights
// than every user has.
func service(name string) (bool, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return false, err
	}
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false, err
	}
	defer windows.CloseServiceHandle(m)
	s, err := windows.OpenService(m, p, windows.SERVICE_QUERY_STATUS)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return false, nil
	}
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return true, nil // only one that exists can refuse
	}
	if err != nil {
		return false, err
	}
	return true, windows.CloseServiceHandle(s)
}
