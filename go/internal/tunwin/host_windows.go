package tunwin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/bropines/tailsocks-desktop/go/internal/hev"
	"github.com/bropines/tailsocks-desktop/go/internal/proc"
	"github.com/bropines/tailsocks-desktop/go/internal/wfpblock"
	"golang.org/x/sys/windows"
	"tailscale.com/tsconst"
)

// NOT CHECKED: nothing in this file has run on Windows. It is built and
// vetted for Windows; the VM test kit (not published) has the steps that try it.

// Windows is the real Host.
type Windows struct{}

var _ Host = Windows{}

// New returns the service's System for this computer, with the real block.
func New(tailscaled, dir string, logf func(string, ...any)) *System {
	return NewSystem(tailscaled, dir, Windows{}, wfpblock.New(tailscaled, logf), logf)
}

// Dir is the service's folder. tailscaled keeps its own state one level up,
// and gives that folder to the system and the administrators alone.
func Dir() (string, error) {
	data, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(data, tsconst.OwnName, "Service"), nil
}

// folderSDDL gives a new folder and what is made in it to the system and
// the administrators, and takes nothing from the folder above.
const folderSDDL = "O:BAG:BAD:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"

// PrepareDir makes the service's folder if it is missing and checks that
// only administrators can change it. It makes nothing in a folder that others
// can change; see prepareDir.
func PrepareDir(dir string) error {
	sd, err := windows.SecurityDescriptorFromString(folderSDDL)
	if err != nil {
		return err
	}
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	return prepareDir(dir, func(d string) error {
		p, err := windows.UTF16PtrFromString(d)
		if err != nil {
			return err
		}
		if err := windows.CreateDirectory(p, sa); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return err
		}
		return nil
	}, Windows{}.Security)
}

// CheckDir only reads.
func CheckDir(dir string) error { return checkDir(dir, 2, Windows{}.Security) }

func (Windows) Security(path string) (Security, error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
		return Security{}, fmt.Errorf("%w: %w", fs.ErrNotExist, err)
	}
	if err != nil {
		return Security{}, err
	}
	return securityOf(sd)
}

// securityOf reads the owner and the access list. An entry of a kind that it
// does not know is an error: it could give rights.
func securityOf(sd *windows.SECURITY_DESCRIPTOR) (s Security, err error) {
	owner, _, err := sd.Owner()
	if err != nil {
		return s, err
	}
	if owner != nil {
		s.Owner = owner.String()
	}
	dacl, _, err := sd.DACL()
	if errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) || err == nil && dacl == nil {
		s.NoDACL = true
		return s, nil
	}
	if err != nil {
		return s, err
	}
	const allowedCallback = 9 // ACCESS_ALLOWED_CALLBACK_ACE_TYPE: the same layout
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return s, err
		}
		kind := ace.Header.AceType
		if kind != windows.ACCESS_ALLOWED_ACE_TYPE && kind != windows.ACCESS_DENIED_ACE_TYPE && kind != allowedCallback {
			return s, fmt.Errorf("its access list has an entry of the unknown kind %d", kind)
		}
		s.ACEs = append(s.ACEs, ACE{
			Allow:       kind != windows.ACCESS_DENIED_ACE_TYPE,
			SID:         (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String(),
			Mask:        uint32(ace.Mask),
			InheritOnly: ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0,
		})
	}
	return s, nil
}

// Launch starts the program without a console, as the official service
// starts its own tailscaled. The pipe's writing end is not inherited, so it
// closes when it is closed here or when this process ends, however it ends.
// tailscaled reads that as the request to end cleanly.
func (Windows) Launch(c Command) (pid int, stdin io.Closer, err error) {
	r, w, err := os.Pipe()
	if err != nil {
		return 0, nil, err
	}
	defer r.Close() // the child has its own copy
	log, err := os.OpenFile(c.Log, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		w.Close()
		return 0, nil, err
	}
	defer log.Close()
	cmd := exec.Command(c.Path, c.Args...)
	cmd.Dir, cmd.Env = filepath.Dir(c.Path), c.Env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = r, log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
	if err := cmd.Start(); err != nil {
		w.Close()
		return 0, nil, err
	}
	go cmd.Wait() // release its handle when it ends
	return cmd.Process.Pid, w, nil
}

func (Windows) Run(ctx context.Context, c Command) ([]byte, error) {
	cmd := exec.CommandContext(ctx, c.Path, c.Args...)
	cmd.Dir, cmd.Env = filepath.Dir(c.Path), c.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.WaitDelay = time.Second
	return cmd.CombinedOutput()
}

func (Windows) Identify(pid int) (proc.ID, error) { return proc.Identify(pid) }
func (Windows) Alive(id proc.ID) (bool, error)    { return id.Alive() }
func (Windows) Environ() []string                 { return os.Environ() }

// Kill checks the start time on the same handle that it ends, so it cannot
// end a later process with the same number.
func (Windows) Kill(id proc.ID) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(id.PID))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil // it has ended
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return err
	}
	if fmt.Sprint(created.Nanoseconds()) != id.Started {
		return nil // another process has its number now
	}
	return windows.TerminateProcess(h, 1)
}

// Daemons lists every tailscaled.exe that runs as the system or with an
// administrator's rights turned on. One whose rights cannot be read is an
// error: it may be such a one.
func (Windows) Daemons() (found []Daemon, err error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if !strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), "tailscaled.exe") {
			continue
		}
		d, rights, err := daemon(e.ProcessID)
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			continue // it has just ended
		}
		if err != nil {
			return nil, fmt.Errorf("tailscaled.exe (PID %d): %w", e.ProcessID, err)
		}
		if rights {
			found = append(found, d)
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return found, nil
}

func daemon(pid uint32) (d Daemon, rights bool, err error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return d, false, err
	}
	defer windows.CloseHandle(h)
	if s, err := windows.WaitForSingleObject(h, 0); err == nil && s == windows.WAIT_OBJECT_0 {
		return d, false, windows.ERROR_INVALID_PARAMETER // ended, but someone holds a handle
	}
	var token windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token); err != nil {
		return d, false, err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return d, false, err
	}
	if user.User.Sid.String() != sidSystem && !token.IsElevated() {
		return d, false, nil
	}
	d.PID = int(pid)
	path := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(path))
	if err := windows.QueryFullProcessImageName(h, 0, &path[0], &n); err != nil {
		return d, false, err
	}
	d.Path = windows.UTF16ToString(path[:n])
	// The command line only says whether it is a proxy without TUN. If it
	// cannot be read, the process counts as one with TUN.
	buf := make([]byte, 64<<10)
	var got uint32
	if err := windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), uint32(len(buf)), &got); err == nil && got >= uint32(unsafe.Sizeof(windows.NTUnicodeString{})) {
		d.CommandLine = (*windows.NTUnicodeString)(unsafe.Pointer(&buf[0])).String()
	}
	return d, true, nil
}

func (Windows) Adapters() (found []Adapter, err error) {
	size := uint32(64 << 10)
	for range 4 {
		buf := make([]uint64, size/8+1) // aligned for the entries
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err = windows.GetAdaptersAddresses(windows.AF_UNSPEC, windows.GAA_FLAG_INCLUDE_ALL_INTERFACES, 0, first, &size)
		if errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			continue
		}
		if errors.Is(err, windows.ERROR_NO_DATA) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		for a := first; a != nil; a = a.Next {
			found = append(found, Adapter{windows.UTF16PtrToString(a.FriendlyName), windows.UTF16PtrToString(a.Description)})
		}
		return found, nil
	}
	return nil, err
}

func (Windows) ServiceRuns(name string) (bool, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return false, err
	}
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false, err
	}
	defer windows.CloseServiceHandle(m)
	h, err := windows.OpenService(m, n, windows.SERVICE_QUERY_STATUS)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer windows.CloseServiceHandle(h)
	var status windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(h, &status); err != nil {
		return false, err
	}
	return status.CurrentState != windows.SERVICE_STOPPED, nil
}

func (Windows) TunnelLUID() (uint64, bool, error) { return wfpblock.TunnelLUID(tsconst.OwnWintunGUID) }

// Elevated reports whether this process has an administrator's rights now.
func Elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

var _ HevWindows = Windows{}

// HevFirewall is HevWindows. The block logs where the service logs.
func (Windows) HevFirewall(tailscaled string) Firewall { return wfpblock.New(tailscaled, log.Printf) }

// HevLUID is HevWindows.
func (Windows) HevLUID() (uint64, bool, error) { return wfpblock.TunnelLUID(hev.WindowsGUID) }
