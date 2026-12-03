package account

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/byedpitest"
)

// What the real ByeDPI does with an option.
const (
	optionUnknown = "unknown"
	optionAlone   = "without a value"
	optionValue   = "with a value"
)

// askByeDPI finds out what an option is. There is no group "x7" or 99, so
// ByeDPI always ends before it listens: an option without a value is followed
// by -Bx7, and for one with a value that is the value, which it may refuse or
// not. Then comes -B99.
func askByeDPI(t *testing.T, program, option string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, program, "-i", "socks5://127.0.0.1", "-p", "1", option, "-Bx7", "-B99")
	c.Env, c.Dir = []string{}, t.TempDir()
	out, err := c.CombinedOutput()
	text := string(out)
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil || err != nil && !errors.As(err, &exit):
		t.Fatalf("%s: %v\n%s", option, err, text)
	case err == nil: // --help and --version
		return optionAlone
	case strings.Contains(text, "invalid value: -B x7"):
		return optionAlone
	case strings.Contains(text, "invalid value: -"):
		return optionValue
	}
	// The messages of the different getopt_long. Where --fake is missing, it
	// is the beginning of several others, so it is refused too.
	for _, refused := range []string{"invalid option", "unknown option", "unrecognized option", "ambiguous"} {
		if strings.Contains(text, refused) {
			return optionUnknown
		}
	}
	t.Fatalf("%s: %v, %s", option, err, text)
	return ""
}

// Because of -B99 at the end, ByeDPI ends before it listens unless it goes
// round in circles. Then it runs until the limit, which is far longer than
// the others need, but short, because its memory grows.
func TestRealByeDPICopiesItself(t *testing.T) {
	program := byedpitest.Program(t)
	limit, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	defer wg.Wait()
	for _, tt := range byeDPICopies {
		flags, _ := SplitByeDPI(tt.flags)
		wg.Go(func() {
			c := exec.CommandContext(limit, program, append(ByeDPIArgs(1, false, flags), "-B99")...)
			c.Env = []string{}
			out, err := c.CombinedOutput()
			loops := limit.Err() != nil
			var exit *exec.ExitError
			if !loops && !errors.As(err, &exit) {
				t.Errorf("%q: %v", tt.flags, err)
			} else if loops != (tt.group != "") {
				t.Errorf("%q: goes round in circles: %v (%v, %s)", tt.flags, loops, err, out)
			}
		})
	}
}

// The table decides what of the user's flags ByeDPI may get. An option that
// only ByeDPI knows, or that takes a value only there, would change how the
// words after it are read.
func TestRealByeDPIOptions(t *testing.T) {
	program := byedpitest.Program(t)
	// The ones that not every system has.
	const some = "DwEFTfSnYP"
	known := 0
	for c := byte('!'); c <= '~'; c++ {
		if c == '-' { // "--" ends the options
			continue
		}
		want := optionUnknown
		o := shortByeDPI(c)
		if o != nil && o.hasValue {
			want = optionValue
		} else if o != nil {
			want = optionAlone
		}
		got := askByeDPI(t, program, "-"+string(c))
		if got != optionUnknown {
			known++
		}
		if got != want && (got != optionUnknown || !strings.Contains(some, string(c))) {
			t.Errorf("-%c is %s in ByeDPI, and %s in the table", c, got, want)
		}
		if o != nil {
			if long := askByeDPI(t, program, "--"+o.long); long != got {
				t.Errorf("-%c is %s, but --%s is %s", c, got, o.long, long)
			}
		}
	}
	if low := len(byeDPIOptions) - len(some); known < low {
		t.Errorf("ByeDPI knows %d options, at least %d were expected", known, low)
	}
	if got := askByeDPI(t, program, "--"+oldTimeout.long); got != optionUnknown {
		t.Errorf("--%s is %s in ByeDPI, so is it the old one?", oldTimeout.long, got)
	}
}

// The meaning of -W, not only its form: as a timeout it must be a number, and
// as a pause it is not checked. The long names always have their own one.
func TestRealByeDPIMeanings(t *testing.T) {
	program := byedpitest.Program(t)
	for option, refused := range map[string]bool{
		"-Wx": true, "--tls-timeout=x": true, "-W1:2:3": false, "--tls-timeout=1:2:3": false,
		"-zx": false, "--await-int=x": false,
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		c := exec.CommandContext(ctx, program, "-i", "socks5://127.0.0.1", "-p", "1", option, "-B99")
		c.Env, c.Dir = []string{}, t.TempDir()
		out, err := c.CombinedOutput()
		cancel()
		want := "invalid value: -B 99"
		if refused {
			want = "invalid value: -W x"
		}
		if err == nil || !strings.Contains(string(out), want) {
			t.Errorf("%s: %v, %s, want %q", option, err, out, want)
		}
	}
}
