package tunwin

import (
	"context"
	"fmt"
	"net"
	"runtime"
	"unsafe"

	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
	"tailscale.com/safesocket"
)

// NOT CHECKED: nothing in this file has run on Windows.

// Listen makes the service's pipe at path, PipePath for the real service.
// The pipe refuses clients from other computers. The caller must have the
// service's lock.
func Listen(path string) (net.Listener, error) { return listen(path, PipeSDDL) }

// ListenAdmin is Listen for AdminPipe: users cannot connect. The access is
// given when the pipe is made, so there is no moment without it.
func ListenAdmin(path string) (net.Listener, error) { return listen(path, AdminPipeSDDL) }

func listen(path, sddl string) (net.Listener, error) {
	ln, err := listenRaw(path, sddl)
	if err != nil {
		return nil, err
	}
	return listener{ln}, nil
}

func listenRaw(path, sddl string) (net.Listener, error) {
	return winio.ListenPipe(path, &winio.PipeConfig{SecurityDescriptor: sddl, InputBufferSize: 4096, OutputBufferSize: 4096})
}

// listener is go-winio's with a Close that does not wait forever (patch 98).
type listener struct{ net.Listener }

func (l listener) Close() error { return safesocket.ClosePipeListener(l.Listener) }

// Dial connects to the service's pipe at path and checks that only an
// administrator can have made it and can serve it. It lets the service see
// who the caller is, and nothing more: the service cannot act as the caller.
func Dial(ctx context.Context, path string) (net.Conn, error) {
	return dial(ctx, path, checkPipe)
}

// DialDaemon connects to the LocalAPI of our tailscaled at path, DaemonPipe
// for the real one, see checkDaemonPipe. tailscaled sees who the caller is.
func DialDaemon(ctx context.Context, path string) (net.Conn, error) {
	return dial(ctx, path, checkDaemonPipe)
}

func dial(ctx context.Context, path string, check func(Security) error) (net.Conn, error) {
	c, err := winio.DialPipeAccessImpLevel(ctx, path, ClientAccess, winio.PipeImpLevelIdentification)
	if err != nil {
		return nil, err
	}
	s, err := pipeSecurityOf(c)
	if err == nil {
		err = check(s)
	}
	if err != nil {
		c.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

func handleOf(c net.Conn) (windows.Handle, error) {
	f, ok := c.(interface{ Fd() uintptr })
	if !ok || f.Fd() == 0 {
		return 0, fmt.Errorf("%T is not a pipe", c)
	}
	return windows.Handle(f.Fd()), nil
}

func pipeSecurityOf(c net.Conn) (Security, error) {
	h, err := handleOf(c)
	if err != nil {
		return Security{}, err
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return Security{}, err
	}
	return securityOf(sd)
}

var procImpersonateNamedPipeClient = windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateNamedPipeClient")

// Identify returns who is at the other end of this connection, as Windows
// says it (Q26). It asks for every connection anew and never by the number of
// a process, which another process could have by then.
//
// Windows hands out the caller's token only to a thread that acts as the
// caller for a moment. The thread does nothing else in that moment and
// returns to itself before anything is decided.
func Identify(c net.Conn) (p tunservice.Peer, err error) {
	h, err := handleOf(c)
	if err != nil {
		return p, err
	}
	if err := procImpersonateNamedPipeClient.Find(); err != nil {
		return p, err
	}
	token, err := clientToken(h)
	if err != nil {
		return p, fmt.Errorf("the caller's identity cannot be read: %w", err)
	}
	defer token.Close()

	var level, n uint32
	if err := windows.GetTokenInformation(token, windows.TokenImpersonationLevel, (*byte)(unsafe.Pointer(&level)), uint32(unsafe.Sizeof(level)), &n); err != nil {
		return p, err
	}
	user, err := token.GetTokenUser()
	if err != nil {
		return p, err
	}
	administrators, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return p, err
	}
	// True only if the group is turned on in this token: for the system, and
	// for an administrator's program that was started "as administrator".
	admin, err := token.IsMember(administrators)
	if err != nil {
		return p, err
	}
	p.ID, p.Admin, err = peer(user.User.Sid.String(), level < windows.SecurityIdentification, admin)
	if err != nil {
		return p, err
	}
	// The process number never says who a caller is: the token did that.
	// It only tells the tailscaled that this service started from every
	// other program of the system (tunservice's ExitNode). Without it that
	// request is refused, and nothing else changes.
	var pid uint32
	if windows.GetNamedPipeClientProcessId(h, &pid) == nil {
		p.PID = int(pid)
	}
	return p, nil
}

func clientToken(pipe windows.Handle) (token windows.Token, err error) {
	runtime.LockOSThread()
	if r, _, e := procImpersonateNamedPipeClient.Call(uintptr(pipe)); r == 0 {
		runtime.UnlockOSThread()
		return 0, e
	}
	err = windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &token)
	if rerr := windows.RevertToSelf(); rerr != nil {
		// Nothing of the service may run as a caller. Its end stops
		// tailscaled cleanly, the block stays, and Windows starts the
		// service again.
		panic(fmt.Errorf("the thread could not stop acting as the caller: %w", rerr))
	}
	runtime.UnlockOSThread()
	return token, err
}
