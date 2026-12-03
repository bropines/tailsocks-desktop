// Command tailsocksd is the layer between the app, the CLI and MCP on one side
// and the tailscaled processes on the other. It needs no special rights.
// Traffic never passes through it.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/folder"
	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/server"
)

// version and build are set by the scripts, see protocol.Layer.
var (
	version = "dev"
	build   = ""
)

func main() {
	if err := run(); err != nil {
		log.Print(err)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	root := flag.String("root", "", "data folder (default: TailSocks in the user's configuration folder)")
	tailscaled := flag.String("tailscaled", "", "path of tailscaled (default: next to this program)")
	socket := flag.Bool("print-socket", false, "print the address clients connect to and exit")
	which := flag.Bool("print-build", false, "print the version and the build as JSON and exit")
	background := flag.Bool("background", false, "write the log to tailsocksd.log in the data folder")
	spawned := flag.Int64("spawned", 0, "when the program that started this layer began, in Unix nanoseconds")
	flag.Parse()
	if flag.NArg() > 0 {
		return fmt.Errorf("unexpected arguments %q", flag.Args())
	}
	if *which {
		return json.NewEncoder(os.Stdout).Encode(protocol.Layer{Version: version, Build: build})
	}
	if *root == "" {
		dir, err := folder.Default()
		if err != nil {
			return err
		}
		*root = dir
	}
	if *socket {
		dir, err := server.Folder(*root)
		if err != nil {
			return err
		}
		path, err := ipc.Path(dir, "layer")
		if err == nil {
			fmt.Println(path)
		}
		return err
	}
	if *tailscaled == "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		name := "tailscaled"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		*tailscaled = filepath.Join(filepath.Dir(exe), name)
	}
	program, err := filepath.Abs(*tailscaled)
	if err != nil {
		return err
	}
	if *background {
		// Errors that end the program go to stderr as well, where the app
		// that started it can read them.
		dir, err := server.Folder(*root)
		if err != nil {
			return err
		}
		// Another layer may be writing to it, so it is rotated only once this
		// one has the folder, see logfile. That needs O_APPEND here.
		f, err := os.OpenFile(server.LogPath(dir), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		log.SetOutput(f)
		debug.SetCrashOutput(f, debug.CrashOptions{})
	}
	options := server.Options{Root: *root, Tailscaled: program, Version: version, Build: build, Logf: log.Printf, Managed: true}
	if *spawned > 0 {
		options.Spawned = time.Unix(0, *spawned)
	}
	if dir, err := folder.Default(); err == nil {
		options.AlsoKept = []string{dir} // its keys are not shared either, with another --root
	}
	s, err := server.New(options)
	if err != nil {
		return err
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		log.Printf("%v: ending, the accounts go on running", <-stop)
		s.Close()
	}()
	return s.Serve()
}
