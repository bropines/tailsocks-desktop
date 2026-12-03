// Command tailsocks-service is the system service for TUN, and its simple
// client. It is a prototype: no installer has it and the app does not use
// it. NOT CHECKED: it has never run on Windows. the VM test kit (not published) says how
// to try it out in the disposable test VM.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
	"github.com/bropines/tailsocks-desktop/go/internal/tunwin"
	"github.com/bropines/tailsocks-desktop/go/internal/wfpblock"
	"golang.org/x/sys/windows/svc"
)

const usage = `usage: tailsocks-service COMMAND
  run                  the service itself; Windows starts it. From an elevated
                       prompt it runs until Ctrl+C
  status               for every user
  on, off              for the owner of TUN; off also ends its block and
                       TUN via hev
  hev-off              for the owner: end TUN via hev, its routes and guard
  kill-switch on|off   for the owner of TUN
  on-failure block|direct
                       for the owner: what happens if TUN fails with the kill
                       switch on; direct goes around the exit node
  control-lookup on|off
                       for the owner, with the kill switch; off unless turned
                       on: if nothing else finds your own control server, the
                       current network's DNS is asked for its name, and it
                       and whoever sees plain DNS there learn the name
  take SID            for an administrator, elevated: choose the owner; this
                       turns TUN off. Your own SID: whoami /user
  block                what is there of the kill switch's block; it only reads
  reset                for an administrator, elevated, with the service
                       stopped: turn TUN off, clean up and end the block
  event-source add|remove
                       for an administrator, elevated, at the installation
                       and the removal: how Windows shows the reason, in its
                       Application log, if the service ends without its own
                       log. Without this the reason is there too`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 {
		switch args[0] {
		case "run":
			return runService()
		case "reset":
			return reset()
		case "block":
			return block()
		}
	}
	if len(args) == 2 && args[0] == "event-source" && (args[1] == "add" || args[1] == "remove") {
		if !tunwin.Elevated() {
			return errors.New("only an administrator can do this: use an elevated prompt")
		}
		return tunwin.SetEventSource(args[1] == "add")
	}
	r, err := request(args)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pipe := tunwin.PipePath
	if tunwin.Elevated() {
		pipe = tunwin.AdminPipe // no user can keep an administrator waiting there
	}
	c, err := tunwin.Dial(ctx, pipe)
	if err != nil {
		return fmt.Errorf("the TUN service does not run, or its pipe is not the service's: %w", err)
	}
	resp, err := tunservice.Call(c, r)
	if err != nil {
		return err
	}
	if resp.Status != nil {
		b, err := json.MarshalIndent(resp.Status, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(b))
	}
	if resp.Error != nil {
		return resp.Error
	}
	return nil
}

func request(args []string) (r tunservice.Request, err error) {
	command, value := "", ""
	if len(args) > 0 {
		command = args[0]
	}
	if len(args) > 1 {
		value = args[1]
	}
	switch {
	case len(args) == 1 && (command == "status" || command == "on" || command == "off" || command == tunservice.MethodHevOff):
		return tunservice.Request{Method: command}, nil
	case len(args) == 2 && command == "take" && value != "":
		return tunservice.Request{Method: tunservice.MethodTake, User: value}, nil
	case len(args) == 2 && command == "kill-switch" && (value == "on" || value == "off"):
		on := value == "on"
		return tunservice.Request{Method: tunservice.MethodSettings, KillSwitch: &on}, nil
	case len(args) == 2 && command == "control-lookup" && (value == "on" || value == "off"):
		on := value == "on"
		return tunservice.Request{Method: tunservice.MethodSettings, ControlLookup: &on}, nil
	case len(args) == 2 && command == "on-failure":
		return tunservice.Request{Method: tunservice.MethodSettings, OnFailure: &value}, nil
	}
	return r, errors.New(usage)
}

// tailscaled is the tailscaled.exe next to this program.
func tailscaled() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), "tailscaled.exe"), nil
}

// block prints what is there of the block and fails unless it is all there
// or all gone.
func block() error {
	path, err := tailscaled()
	if err != nil {
		return err
	}
	s, err := wfpblock.New(path, log.Printf).State()
	if err != nil {
		return err
	}
	fmt.Println(s)
	for _, name := range s.Missing {
		if !s.Off() {
			fmt.Println("  missing:", name)
		}
	}
	fmt.Printf("  the tunnel is open in it: %v\n  provider %s, sublayer %s\n", s.Tunnel, wfpblock.ProviderID, wfpblock.SublayerID)
	if !s.On() && !s.Off() {
		return errors.New("the block is damaged: traffic may go around the tunnel. The service sets it up again; \"tailsocks-service reset\" takes it away")
	}
	return nil
}

// reset is the way out without the service: for an uninstall, and when the
// service does not start.
func reset() error {
	if !tunwin.Elevated() {
		return errors.New("only an administrator can do this: use an elevated prompt")
	}
	path, err := tailscaled()
	if err != nil {
		return err
	}
	dir, err := tunwin.Dir()
	if err != nil {
		return err
	}
	log.SetFlags(0)
	if err := tunwin.CheckDir(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		// Its files could have been written by another user, and they say
		// which process to end. So they are not read: TUN is found by
		// looking for tailscaled, and the block is taken away in any case.
		log.Printf("the folder is not used: %v", err)
		dir = filepath.Join(dir, "not-used")
	}
	return tunservice.Reset(dir, tunwin.New(path, dir, log.Printf), log.Printf)
}

// runService runs under Windows' service manager, or, started by hand, in
// the foreground.
func runService() error {
	// After a panic, which serve has logged: the entry is for whoever looks
	// at Windows' log, the code tells the manager that it was a crash, so
	// that it starts the service again (tunwin.SetRecovery). The block stays.
	tunservice.Panicked = func(text string) {
		tunwin.Tell(tunwin.WriteEvent, text)
		os.Exit(2)
	}
	isService := false
	// These come before Execute, so before service.log. Execute writes the
	// entry for its own errors, and svc.Run does not return them.
	if err := tunwin.Explain(func(func()) (err error) {
		if isService, err = svc.IsWindowsService(); err == nil && isService {
			err = svc.Run(tunwin.ServiceName, service{})
		}
		return err
	}, tunwin.WriteEvent); err != nil || isService {
		return err
	}
	if !tunwin.Elevated() {
		return errors.New("only an administrator can do this: use an elevated prompt")
	}
	stop := make(chan struct{})
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	go func() {
		<-interrupt
		close(stop)
	}()
	return serve(stop, func() {}, func() {}, os.Stderr, false)
}

// serve returns when stop is closed and tailscaled has ended. It calls logged
// when it has service.log, see tunwin.Explain. managed: Windows' service
// manager runs it.
func serve(stop <-chan struct{}, ready, logged func(), also io.Writer, managed bool) error {
	path, err := tailscaled()
	if err != nil {
		return err
	}
	dir, err := tunwin.Dir()
	if err != nil {
		return err
	}
	if err := tunwin.PrepareDir(dir); err != nil {
		return err
	}
	// The folder is the administrators' alone, and so is the log.
	logPath := filepath.Join(dir, "service.log")
	if err := logfile.Trim(logPath, logfile.MaxSize); err != nil {
		return err
	}
	f, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	logged()
	out := io.Writer(f)
	if also != nil {
		out = io.MultiWriter(f, also)
	}
	logger := log.New(out, "", log.LstdFlags)
	logf := logger.Printf
	defer tunservice.Catch(logf, "the service")
	// What the runtime says when it ends the process by itself, such as
	// after an exception in a system library, goes to the log too: a
	// service's standard error goes nowhere.
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		logf("a crash would not be logged: %v", err)
	}
	if managed {
		if err := tunwin.SetRecovery(); err != nil {
			logf("%v", err)
		}
	}

	sys := tunwin.New(path, dir, logf)
	s, err := tunservice.Open(dir, sys, logf)
	if err != nil {
		logf("%v", err)
		return err
	}
	// The one that tailscaled waits for comes first.
	admins, err := tunwin.ListenAdmin(tunwin.AdminPipe)
	if err != nil {
		logf("the pipe %s: %v", tunwin.AdminPipe, err)
		return errors.Join(err, s.Close())
	}
	users, err := tunwin.Listen(tunwin.PipePath)
	if err != nil {
		logf("the pipe %s: %v", tunwin.PipePath, err)
		admins.Close()
		return errors.Join(err, s.Close())
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer tunservice.Catch(logf, "the watch of the tunnel")
		sys.Watch(ctx)
	}()
	ready()
	s.ServeUntil(stop, tunwin.Identify, admins, users)
	cancel()
	err = s.Close()
	if err != nil {
		logf("%v", err)
	}
	return err
}

type service struct{}

// Execute is called by Windows. A stop, and the time before the computer
// shuts down, end tailscaled cleanly; the block stays (see tunservice.Close).
//
// The reason for a failure is in service.log, or in Windows' Application log
// if the service had no service.log yet.
func (service) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (specific bool, code uint32) {
	stop := make(chan struct{}, 1)
	go func() {
		for r := range requests {
			switch r.Cmd {
			case svc.Interrogate:
				status <- r.CurrentStatus
			case svc.Stop, svc.PreShutdown:
				select {
				case stop <- struct{}{}:
				default: // it is already stopping
				}
			}
		}
	}()
	report := func(r tunwin.Report) {
		switch r {
		case tunwin.Starting:
			status <- svc.Status{State: svc.StartPending}
		case tunwin.Running:
			status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptPreShutdown}
		case tunwin.Stopping:
			// Asking tailscaled, the wait for it and the cleanup.
			status <- svc.Status{State: svc.StopPending, WaitHint: 90_000}
		}
	}
	serveIt := func(stop <-chan struct{}, ready func()) error {
		return tunwin.Explain(func(logged func()) error { return serve(stop, ready, logged, nil, true) }, tunwin.WriteEvent)
	}
	if tunwin.UnderManager(stop, report, serveIt) {
		return true, 1
	}
	return false, 0
}
