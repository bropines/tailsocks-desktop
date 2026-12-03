package tunservice

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
)

// A panic in a goroutine ends the whole process, and a service has no
// terminal for the runtime's message: on Windows the service ended without a
// line (kit 8, the kill switch turned on again), and Windows did not restart
// it. So every goroutine of the service catches its panic, logs it with the
// stack and ends the process with an error. The service manager then starts
// the service again, and the next start sets up the block before anything
// else (Open). The block stays in the system as it is meanwhile: going on
// after a panic could leave it in a state that nothing checks.

// Panicked is called after a panic has been logged, with a short text
// without the stack that a system log may show. It must end the process with
// an error. Tests replace it.
var Panicked = func(text string) { os.Exit(2) }

// Catch is deferred first thing in a goroutine of the service, also by the
// commands that run it. where names the goroutine.
func Catch(logf func(string, ...any), where string) { report(logf, where, recover()) }

// catch is Catch with the service's log. recover works only when the deferred
// function itself calls it, so neither calls the other.
func (s *Service) catch(where string) { report(s.logf, where, recover()) }

func report(logf func(string, ...any), where string, v any) {
	if v == nil {
		return
	}
	logf("panic in %s: %v\n%s", where, v, debug.Stack())
	// Only a runtime error is certain to name nothing of other users, such
	// as the path of one of their programs: the short text may go where
	// every user can read it.
	text := fmt.Sprintf("The TUN service ended after an internal error in %s; service.log has its text and stack.", where)
	if err, ok := v.(runtime.Error); ok {
		text = fmt.Sprintf("The TUN service ended after an internal error in %s: %.300s. service.log has its stack.", where, err.Error())
	}
	Panicked(text)
}
