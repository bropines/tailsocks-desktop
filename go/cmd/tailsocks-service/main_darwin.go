// Command tailsocks-service is the system service for TUN, and its simple
// client. It is a prototype: no package has it and the app does not use it.
// On macOS nothing of it has run; docs/TUN-TESTS.md says how to try it out in
// a disposable VM.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/bropines/tailsocks-desktop/go/internal/logfile"
	"github.com/bropines/tailsocks-desktop/go/internal/tunmac"
	"github.com/bropines/tailsocks-desktop/go/internal/tunservice"
)

const usage = `usage: tailsocks-service COMMAND
  run                  the service itself; launchd starts it
  status               for every user
  on, off              for the owner of TUN; off also ends its block and
                       TUN via hev
  hev-off              for the owner: end TUN via hev, its routes and guard
  kill-switch on|off   for the owner of TUN
  on-failure block|direct
                       for the owner: what happens if TUN fails with the kill
                       switch on; direct goes around the exit node
  take UID             for root (sudo): choose the owner; this turns TUN off
  ssh on|off           for root (sudo): Tailscale SSH for TUN, off unless
                       turned on. With it, whoever controls the owner's
                       tailnet can log in to this computer as any user, also
                       as root
  reset                for root (sudo), with the service stopped: turn TUN off,
                       end a tailscaled of ours that still runs, clean up and
                       end the block

The kill switch blocks everything that does not go through TUN while an exit
node is selected, also when TUN has failed, and a browser's way to a login
page too. To get out, select no exit node, or use "off". If this program is
gone: ` + tunmac.LastWay

// blocked is shown with a status that has the block on.
const blocked = `The kill switch lets nothing out except through TUN. If TUN does not work
or asks for a login, a browser cannot reach the internet either: select no
exit node, or allow direct access with "tailsocks-service off".`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && (args[0] == "run" || args[0] == "reset") {
		return system(args[0])
	}
	r, err := request(args)
	if err != nil {
		return err
	}
	socket := tunmac.Socket
	if os.Getuid() == 0 {
		socket = tunmac.AdminSocket // no user can keep root waiting there
	}
	c, err := net.Dial("unix", socket)
	if err != nil {
		return fmt.Errorf("the TUN service does not run: %w", err)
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
		if resp.Status.Block == tunservice.BlockOn {
			fmt.Fprintln(os.Stderr, blocked)
		}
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
	case len(args) == 2 && command == "ssh" && (value == "on" || value == "off"):
		on := value == "on"
		if on {
			fmt.Fprintln(os.Stderr, tunservice.SSHWarning)
		}
		return tunservice.Request{Method: tunservice.MethodSSH, SSH: &on}, nil
	case len(args) == 2 && command == "on-failure":
		return tunservice.Request{Method: tunservice.MethodSettings, OnFailure: &value}, nil
	}
	return r, errors.New(usage)
}

func system(command string) error {
	if os.Getuid() != 0 {
		return errors.New("only root can do this")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	host := tunmac.NewHost()
	sys := tunmac.NewSystem(filepath.Join(filepath.Dir(exe), "tailscaled"), tunmac.Dir,
		host, tunmac.NewPF(host, tunmac.Dir, host.Boot), log.Printf)
	if command == "reset" {
		log.SetFlags(0)
		return tunservice.Reset(tunmac.Dir, sys, log.Printf)
	}
	// launchd puts what is printed into a file, which nothing else trims.
	// Only root may read it.
	if err := os.MkdirAll(tunmac.Dir, 0o700); err != nil {
		return err
	}
	if err := logfile.Trim(filepath.Join(tunmac.Dir, "service.log"), logfile.MaxSize); err != nil {
		log.Printf("the log could not be trimmed: %v", err)
	}
	// Before anything is started, so that no signal is missed.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	s, err := tunservice.Open(tunmac.Dir, sys, log.Printf)
	if err != nil {
		return err
	}
	// The one that tailscaled waits for comes first.
	admins, err := tunmac.ListenAdmin(tunmac.AdminSocket)
	if err != nil {
		return errors.Join(err, s.Close())
	}
	users, err := tunmac.Listen(tunmac.Socket)
	if err != nil {
		admins.Close()
		return errors.Join(err, s.Close())
	}
	go func() {
		log.Printf("%v: ending", <-stop)
		admins.Close()
		users.Close()
	}()
	s.ServeAll(tunmac.Identify, admins, users)
	return s.Close()
}
