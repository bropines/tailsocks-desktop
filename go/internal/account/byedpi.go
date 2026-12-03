package account

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// ByeDPI (https://github.com/hufrea/byedpi, MIT) is a program of its own that
// changes how the beginning of a connection is cut into packets. What it does
// for an account is in byedpi.go of the supervisor. Here is which of the
// user's flags it gets, as in Android's core/ByeDpiFlags.kt and core/ByeDpiRun.kt
// (commit c2224f4be8167e51864d451da36895bbd815b58b).

// DefaultByeDPI is Android's built-in profile. It runs if there are no flags,
// if none of them is accepted, or if ByeDPI refuses them: a byte of urgent data
// after the first one, one fake UDP packet (which nothing here uses), and the
// ClientHello in two TLS records, cut five bytes before the end of the name.
// It has these three options on every system.
const DefaultByeDPI = "-o1 -a1 -r-5+se"

const maxByeDPIFlags = 4096 // Windows has a limit for a whole command line

type byeDPIOption struct {
	short    byte
	long     string
	hasValue bool
	allowed  bool
}

// byeDPIOptions mirrors options[] in main.c of the commit in
// packaging/byedpi/pin.env, with what only some systems have. A test compares
// it with the real program. Android has an older commit (ba53229), see
// changedByeDPI. The release v0.17.3 has other options again, but all of them
// print the same version. Not allowed is what listens, goes to the background,
// reads or writes files, or sends the connections somewhere else.
var byeDPIOptions = []byeDPIOption{
	{'D', "daemon", false, false},
	{'w', "pidfile", true, false},
	{'N', "no-domain", false, true},
	{'X', "no-ipv6", false, true},
	{'U', "no-udp", false, true},
	{'h', "help", false, false},
	{'v', "version", false, false},
	{'i', "ip", true, false},
	{'p', "port", true, false},
	{'E', "transparent", false, false},
	{'I', "conn-ip", true, false},
	{'b', "buf-size", true, true},
	{'c', "max-conn", true, true},
	{'x', "debug", true, true},
	{'F', "tfo", false, true},
	{'A', "auto", true, true},
	{'L', "auto-mode", true, true},
	{'u', "cache-ttl", true, true},
	{'T', "tcp-timeout", true, true}, // see changedByeDPI
	{'W', "tls-timeout", true, true}, // see changedByeDPI
	{'B', "copy", true, true},
	{'y', "cache-file", true, false},
	{'K', "proto", true, true},
	{'H', "hosts", true, false},
	{'V', "pf", true, true},
	{'R', "round", true, true},
	{'s', "split", true, true},
	{'d', "disorder", true, true},
	{'o', "oob", true, true},
	{'q', "disoob", true, true},
	{'f', "fake", true, true},
	{'S', "md5sig", false, true},
	{'n', "fake-sni", true, true},
	{'t', "ttl", true, true},
	{'l', "fake-data", true, true}, // see allows
	{'O', "fake-offset", true, true},
	{'Q', "fake-tls-mod", true, true},
	{'e', "oob-data", true, true},
	{'M', "mod-http", true, true},
	{'r', "tlsrec", true, true},
	{'m', "tlsminor", true, true},
	{'a', "udp-fake", true, true},
	{'g', "def-ttl", true, true},
	{'Z', "wait-send", false, true},
	{'z', "await-int", true, true},
	{'Y', "drop-sack", false, true},
	{'P', "protect-path", true, false},
	{'j', "ipset", true, false},
	{'C', "connect-to", true, false},
	{'0', "rst", false, true}, // it only ends connections
	{'#', "comment", true, true},
	{'/', "cache-merge", true, false},
}

// oldTimeout was the long name of -T. ByeDPI does not know it any more. It is
// here so that it is still rejected together with its value.
var oldTimeout = byeDPIOption{long: "timeout", hasValue: true}

// changedByeDPI says why an option is not used in this form, or "". ByeDPI
// changed some in its commit 29eaf32, and flags from before may be saved here,
// in Android, or in an advice on the internet. So only those forms are used
// that mean the same in both, or that one of them refuses:
//   - -W was the pause of --await-int, in milliseconds, and is --tls-timeout
//     now, in seconds. Both long names only ever had their one meaning.
//   - After a colon -T (--timeout) had the limits for the answer. Now it has
//     the number of bytes after which the TCP timeout ends. Nobody who wrote
//     --tcp-timeout can have meant the old ones. -T with one number is the
//     same in both.
//
// This is decided by the flags alone, so it needs nothing that an older layer
// could lose, and is the same wherever they come from.
func (o *byeDPIOption) changedByeDPI(value string, long bool) string {
	switch {
	case o == &oldTimeout:
		return "ByeDPI does not have --timeout any more. Use -T with one number of seconds, --tcp-timeout=SECONDS:BYTES or --tls-timeout=SECONDS:COUNT:BYTES"
	case o.short == 'W' && !long:
		return "-W has got another meaning in ByeDPI. Use --await-int=MILLISECONDS for the old one (a pause), or --tls-timeout=SECONDS for the new one"
	case o.short == 'T' && !long && strings.Contains(value, ":"):
		return "-T with a colon has got another meaning in ByeDPI. Use --tcp-timeout=SECONDS:BYTES for the new one. The old limits are now part of --tls-timeout=SECONDS:COUNT:BYTES, which also waits for the first answer"
	}
	return ""
}

func shortByeDPI(c byte) *byeDPIOption {
	for n := range byeDPIOptions {
		if byeDPIOptions[n].short == c {
			return &byeDPIOptions[n]
		}
	}
	return nil
}

// longByeDPI also takes the beginning of one name, as getopt_long does. It
// knows oldTimeout only if nothing else begins like that.
func longByeDPI(name string) (found *byeDPIOption) {
	if name == "" {
		return nil
	}
	for n := range byeDPIOptions {
		if byeDPIOptions[n].long == name {
			return &byeDPIOptions[n]
		}
	}
	for n := range byeDPIOptions {
		if !strings.HasPrefix(byeDPIOptions[n].long, name) {
			continue
		}
		if found != nil {
			return nil
		}
		found = &byeDPIOptions[n]
	}
	if found == nil && strings.HasPrefix(oldTimeout.long, name) {
		return &oldTimeout
	}
	return found
}

// allows also looks at the value of --fake-data: it is a file, unless it
// begins with a colon.
func (o *byeDPIOption) allows(value string) bool {
	return o.allowed && (o.short != 'l' || strings.HasPrefix(value, ":"))
}

// byeDPIUse gets each option that byeDPIWord finds, and what changedByeDPI
// says about it.
type byeDPIUse func(o *byeDPIOption, value, changed string)

func (o *byeDPIOption) accept(value string, long bool, use byeDPIUse) bool {
	changed := o.changedByeDPI(value, long)
	use(o, value, changed)
	return changed == "" && o.allows(value)
}

// SplitByeDPI divides the user's flags into those that ByeDPI may get and the
// others. It reads them as getopt_long does. A word is accepted only if every
// option in it is, and goes together with the value after it. Whether a value
// makes sense only ByeDPI knows.
func SplitByeDPI(flags string) (accepted, rejected []string) {
	accepted, rejected, _ = splitByeDPI(flags)
	return accepted, rejected
}

// splitByeDPI also says why the first option whose meaning has changed is not
// used.
func splitByeDPI(flags string) (accepted, rejected []string, changed string) {
	words := strings.Fields(flags)
	for at := 0; at < len(words); {
		used := 1
		ok := byeDPIWord(words[at], func() string { // the value is the next word
			if at+1 == len(words) {
				return ""
			}
			used = 2
			return words[at+1]
		}, func(_ *byeDPIOption, _, why string) { changed = cmp.Or(changed, why) })
		if ok {
			accepted = append(accepted, words[at:at+used]...)
		} else {
			rejected = append(rejected, words[at:at+used]...)
		}
		at += used
	}
	return accepted, rejected, changed
}

// copiesItself finds a --copy of the group that it is in. ByeDPI goes back to
// the beginning of that group, comes to the same --copy again, and never
// starts. The groups are counted from 1, and each --auto begins another one.
// flags are accepted ones.
func copiesItself(flags []string) error {
	group, found := 1, 0
	for at := 0; at < len(flags); at++ {
		byeDPIWord(flags[at], func() string {
			at++
			if at >= len(flags) {
				return ""
			}
			return flags[at]
		}, func(o *byeDPIOption, value, _ string) {
			switch {
			case o.short == 'A':
				group++
			case o.short == 'B' && found == 0 && copiedGroup(value) == group:
				found = group
			}
		})
	}
	if found == 0 {
		return nil
	}
	return fmt.Errorf("ByeDPI would never start with these flags: -B%d (--copy=%d) copies the group that it is in itself. It can only copy an earlier group, so it must come after another -A (--auto)", found, found)
}

// copiedGroup reads a number as strtol does: what comes after it does not
// count, and it may be octal or hexadecimal. 0 is no group, and "i" is
// something else.
func copiedGroup(value string) int {
	value = strings.TrimPrefix(value, "+")
	digits, base := "0123456789", 10
	switch lower := strings.ToLower(value); {
	case strings.HasPrefix(lower, "0x"):
		value, digits, base = value[2:], "0123456789abcdefABCDEF", 16
	case strings.HasPrefix(value, "0"):
		digits, base = "01234567", 8
	}
	end := len(value) - len(strings.TrimLeft(value, digits))
	n, err := strconv.ParseInt(value[:end], base, 32)
	if err != nil {
		return 0
	}
	return int(n)
}

// byeDPIWord says whether a word is accepted. It calls next if the value is
// not in the word itself, and use for each option up to the first one that is
// not accepted.
func byeDPIWord(word string, next func() string, use byeDPIUse) bool {
	if long, ok := strings.CutPrefix(word, "--"); ok && long != "" {
		name, value, attached := strings.Cut(long, "=")
		o := longByeDPI(name)
		if o == nil {
			return false
		}
		if o.hasValue && !attached {
			value = next()
		}
		return o.accept(value, true, use)
	}
	short, ok := strings.CutPrefix(word, "-")
	if !ok || short == "" {
		return false // ByeDPI takes nothing but options
	}
	for n := range len(short) {
		o := shortByeDPI(short[n])
		if o == nil {
			return false
		}
		if o.hasValue {
			value := short[n+1:]
			if value == "" {
				value = next()
			}
			return o.accept(value, false, use)
		}
		if !o.accept("", false, use) {
			return false
		}
	}
	return true
}

// ChooseByeDPI returns the flags to start ByeDPI with, the ones that are not
// used, and whether the built-in profile stands in for the user's flags. That
// is also so for saved flags that ByeDPI would never start with.
func ChooseByeDPI(flags string) (use, ignored []string, builtIn bool) {
	use, ignored = SplitByeDPI(flags)
	if copiesItself(use) != nil {
		return strings.Fields(DefaultByeDPI), strings.Fields(flags), true
	}
	if len(use) == 0 {
		return strings.Fields(DefaultByeDPI), ignored, true
	}
	return use, ignored, false
}

// ByeDPIArgs are its arguments: where to listen, and then what to do. It
// listens only on 127.0.0.1, and only for SOCKS5. Android takes a random
// address in 127.0.0.0/8, but macOS has only this one.
//
// -U refuses UDP, which tailscaled never asks for. Otherwise each client of
// its SOCKS5 that asks gets another random UDP port on 127.0.0.1, which no
// policy closes: a device in the tailnet could use it (Android has no -U).
func ByeDPIArgs(port int, noIPv6 bool, flags []string) []string {
	args := []string{"-i", "socks5://127.0.0.1", "-p", fmt.Sprint(port), "-U"}
	if noIPv6 {
		args = append(args, "-X")
	}
	return append(args, flags...)
}

// CheckByeDPIFlags only refuses what no program can be started with, what
// ByeDPI never starts with, and what has got another meaning: only the user
// knows which one is meant. Which flags are used is decided at each start, also
// for those that were saved before.
func CheckByeDPIFlags(flags string) (string, error) {
	flags = strings.Join(strings.Fields(flags), " ")
	switch {
	case len(flags) > maxByeDPIFlags:
		return "", fmt.Errorf("the flags for ByeDPI can have up to %d bytes", maxByeDPIFlags)
	case strings.ContainsRune(flags, 0):
		return "", errors.New("the flags for ByeDPI cannot have a zero byte")
	}
	accepted, _, changed := splitByeDPI(flags)
	if err := copiesItself(accepted); err != nil {
		return "", err
	}
	if changed != "" {
		return "", errors.New(changed)
	}
	return flags, nil
}

// CheckByeDPIProgram checks the path of a program that the user chose. "" is
// the one of this package. Only a full path is taken: nothing is ever looked
// for in PATH or in the current folder. Whether the file is there is checked
// at each start, since it can go away at any time.
func CheckByeDPIProgram(path string) (string, error) {
	path = strings.TrimSpace(path)
	switch {
	case path == "":
		return "", nil
	case !filepath.IsAbs(path):
		return "", errors.New("the program for ByeDPI needs its full path")
	case strings.ContainsRune(path, 0):
		return "", errors.New("the path of the program for ByeDPI cannot have a zero byte")
	case runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(path), ".exe"):
		// Windows would run a .bat or .cmd through its shell.
		return "", errors.New("the program for ByeDPI must be an .exe file")
	}
	return filepath.Clean(path), nil
}

// AllPorts are all ports on 127.0.0.1 that the account keeps. Each one is
// closed to the tailnets of all accounts, unless the user opens a proxy.
func (a Account) AllPorts() []int {
	ports := []int{a.SocksPort, a.HTTPPort}
	if a.Options.ByeDPIPort != 0 {
		ports = append(ports, a.Options.ByeDPIPort)
	}
	if a.Settings.DrivePort != 0 {
		ports = append(ports, a.Settings.DrivePort)
	}
	if a.Settings.PACPort != 0 {
		ports = append(ports, a.Settings.PACPort)
	}
	return ports
}

// FreePort chooses a port as for the proxies, and records nothing.
func (s *Store) FreePort(busy func(port int) error) (int, error) {
	return freePort(s.taken(), busy)
}

// SetByeDPI is SetOptions for a port from FreePort, which another account may
// have got in between. If the port goes away, the same step puts it into
// Closed, see save.
func (s *Store) SetByeDPI(id string, o Options) error {
	a, err := s.get(id)
	if err != nil {
		return err
	}
	if port := o.ByeDPIPort; port != 0 && port != a.Options.ByeDPIPort && s.taken()[port] {
		return fmt.Errorf("port %d was taken in the meantime, try again", port)
	}
	return s.SetOptions(id, o)
}
