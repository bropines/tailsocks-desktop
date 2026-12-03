package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/winfsp/cgofuse/fuse"
	"golang.org/x/sys/windows"

	"github.com/bropines/tailsocks-desktop/go/internal/davfs"
)

// How long WinFsp may take to show the drive.
const mountLimit = 20 * time.Second

func run(report func(string)) error {
	c, err := parse(os.Args[1:])
	if err != nil {
		return err
	}
	password, err := readPassword(os.Stdin)
	if err != nil {
		return err
	}
	client, err := davfs.NewClient(c.url, c.user, password)
	if err != nil {
		return err
	}
	if _, err := client.Stat("/"); err != nil {
		return fmt.Errorf("the proxy does not answer: %w", err)
	}

	stop, err := event(stopEvent(c.port))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(stop)
	force, err := event(forceEvent(c.port))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(force)
	rep, err := newReporter(c.status)
	if err != nil {
		return fmt.Errorf("the status file: %w", err)
	}
	defer rep.close()

	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return err
	}
	letter, ok := freeLetter(mask)
	if !ok {
		return errors.New("no drive letter is free")
	}
	tmp, err := os.MkdirTemp("", "tailsocks-mount-") // in the user's own temporary folder
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	fs := davfs.New(client, tmp)
	fs.Failed = rep.failed
	defer fs.Close()

	host := fuse.NewFileSystemHost(&adapter{fs: fs})
	host.SetCapReaddirPlus(true)
	host.SetCapDeleteAccess(true) // Access with DELETE_OK, see adapter.Access
	opts := []string{"-o", "uid=-1,gid=-1", "-o", "volname=" + label(c.port)}
	ended := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil { // cgofuse panics without WinFsp
				ended <- fmt.Errorf("WinFsp: %v", r)
			}
		}()
		if host.Mount(letter, opts) {
			ended <- nil
		} else {
			ended <- errors.New("WinFsp did not mount the drive")
		}
	}()

	bit := uint32(1) << (letter[0] - 'A')
	limit := time.After(mountLimit)
	for mounted := false; !mounted; {
		select {
		case err := <-ended:
			if err == nil {
				err = errors.New("the drive ended at once")
			}
			return err
		case <-limit:
			host.Unmount()
			return fmt.Errorf("WinFsp did not show %s in %v", letter, mountLimit)
		case <-time.After(100 * time.Millisecond):
			now, _ := windows.GetLogicalDrives()
			mounted = now&bit != 0
		}
	}
	report("mounted " + letter)

	go func() {
		for {
			got, err := windows.WaitForMultipleObjects([]windows.Handle{stop, force}, false, windows.INFINITE)
			switch {
			case err != nil:
				rep.refused(fmt.Sprintf("waiting for Disconnect failed (%v), so the drive was removed", err))
			case got == windows.WAIT_OBJECT_0+1:
			default:
				why := drain(fs, drainLimit)
				if why != "" {
					windows.ResetEvent(stop) // before it is said, so that the next one counts
					rep.refused(why)
					continue
				}
			}
			host.Unmount()
			return
		}
	}()
	return <-ended
}

// event makes an event of this session that the app sets. One that exists is
// another tailsocks-mount of the same proxy.
func event(text string) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateEvent(nil, 1, 0, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(h)
		return 0, errors.New("this proxy is already connected as a disk")
	}
	if err != nil {
		return 0, fmt.Errorf("the event %s: %w", text, err)
	}
	return h, nil
}
