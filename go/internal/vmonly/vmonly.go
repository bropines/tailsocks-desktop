// Package vmonly keeps the tests that change Windows itself inside the
// disposable test VM. Such a test runs only if all of this holds: it was
// asked for with its flag, the VM's marker file is there (the one that
// packaging/windows-kit/run.cmd also wants), and the caller says that it has
// an administrator's rights. Everything else only reads the system.
package vmonly

import (
	"fmt"
	"os"
	"strings"
)

// Flag is the name of the flag, for the test programs that define it.
const Flag = "tailsocks-vm-changes"

const (
	marker = `C:\ProgramData\TailSocksS2\disposable-vm.txt`
	word   = "tailsocks-s2-disposable-vm"
)

// Refusal returns why a test that changes the system must not run, or "".
func Refusal(asked, elevated bool) string { return refusal(marker, asked, elevated) }

func refusal(file string, asked, elevated bool) string {
	if !asked {
		return "it changes Windows and runs only with -" + Flag + ", in the disposable test VM"
	}
	b, err := os.ReadFile(file)
	if err != nil || strings.TrimSpace(string(b)) != word {
		return fmt.Sprintf("this is not the disposable test VM: %s must hold exactly %s", file, word)
	}
	if !elevated {
		return "it needs an administrator's rights (an elevated prompt)"
	}
	return ""
}

// The same for macOS. The marker is made by hand in a new VM, see
// docs/TUN-TESTS.md. The VM "s3" of the exit node spike is logged in to a real
// tailnet and must never be used: it is known by the folder of that spike.
const (
	macMarker = "/etc/tailsocks-disposable-vm"
	macS3     = "/var/tmp/tailsocks-s3"
)

// MacRefusal returns why a test that changes macOS (pf, routes, DNS, launchd)
// must not run, or "".
func MacRefusal(asked, root bool) string { return macRefusal(macMarker, macS3, asked, root) }

func macRefusal(file, s3 string, asked, root bool) string {
	if !asked {
		return "it changes macOS and runs only with -" + Flag + ", in a disposable test VM"
	}
	b, err := os.ReadFile(file)
	if err != nil || strings.TrimSpace(string(b)) != word {
		return fmt.Sprintf("this is not a disposable test VM: %s must hold exactly %s", file, word)
	}
	if _, err := os.Lstat(s3); err == nil || !os.IsNotExist(err) {
		return fmt.Sprintf("this looks like the VM of the exit node spike, which is logged in to a real tailnet (%s exists or cannot be checked): use a new VM", s3)
	}
	if !root {
		return "it needs root (sudo)"
	}
	return ""
}
