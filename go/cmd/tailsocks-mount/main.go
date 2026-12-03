// Command tailsocks-mount shows the layer's WebDAV proxy for other programs as
// a drive in Windows, through WinFsp. Windows' own WebDAV client sends no
// password over plain http unless that is allowed for the whole computer,
// which TailSocks never changes. The app starts it after a click on "Connect
// as disk"; nothing else does.
//
//	tailsocks-mount -url http://127.0.0.1:PORT/ -user tailsocks [-status FILE]
//
// The password is the first line of its standard input, never an argument.
// It says how it went in one line of its output, "mounted X:" or "error: …",
// and then closes it. After that it keeps FILE (JSON, see status) with the
// last change that failed and why the last "Disconnect" did not disconnect,
// and a log of every failure in FILE.log. The drive's label is
// TailSocks-PORT, which is how the app finds it again, also after its own
// restart.
//
// The event Local\TailSocks-Disk-PORT is "Disconnect": it waits up to 10 s
// for open files to be closed and their changes sent, and then removes the
// drive; if a file is still open, it stays and FILE says which. The event
// Local\TailSocks-Disk-PORT-force removes it at once.
//
// Whether a share may be changed is asked before anything is changed: files
// of a read-only share are read-only, so that Windows refuses to write or
// delete them where the program sees the error.
//
// It needs no cgo: cgofuse loads WinFsp's DLL itself. WinFsp is not in the
// package; the app says when it is missing and links to its download page.
// On other systems it only says that it is not for them.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
)

type config struct {
	url    string
	user   string
	port   string
	status string
}

func parse(args []string) (config, error) {
	var c config
	flags := flag.NewFlagSet("tailsocks-mount", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&c.url, "url", "", "the address of the proxy")
	flags.StringVar(&c.user, "user", "tailsocks", "the user name of the proxy")
	flags.StringVar(&c.status, "status", "", "the file of the status for the app")
	if err := flags.Parse(args); err != nil {
		return c, err
	}
	if flags.NArg() > 0 {
		return c, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	u, err := url.Parse(c.url)
	if err != nil || u.Port() == "" {
		return c, fmt.Errorf("-url %q has no port", c.url)
	}
	c.port = u.Port()
	return c, nil
}

// Label is the drive's label, by which the app knows it.
func label(port string) string { return "TailSocks-" + port }

// stopEvent is what the app sets to disconnect it.
func stopEvent(port string) string { return `Local\TailSocks-Disk-` + port }

// forceEvent is what the app sets to disconnect it also with open files.
func forceEvent(port string) string { return stopEvent(port) + "-force" }

// readPassword takes the first line. An empty one is no password.
func readPassword(r io.Reader) (string, error) {
	line, err := bufio.NewReader(io.LimitReader(r, 4096)).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", errors.New("no password on the standard input")
	}
	return line, nil
}

// freeLetter is the last free drive letter from Z: down to D:, as network
// drives are usually given. mask is that of GetLogicalDrives.
func freeLetter(mask uint32) (string, bool) {
	for l := 'Z'; l >= 'D'; l-- {
		if mask&(1<<(l-'A')) == 0 {
			return string(l) + ":", true
		}
	}
	return "", false
}

func main() {
	reported := false
	report := func(line string) {
		if !reported {
			reported = true
			fmt.Fprintln(os.Stdout, line)
			os.Stdout.Close()
		}
	}
	if err := run(report); err != nil {
		report("error: " + strings.ReplaceAll(err.Error(), "\n", " "))
		os.Exit(1)
	}
}
