package supervisor

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/bropines/tailsocks-desktop/go/internal/ipc"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// CLI is how the user's own terminal reaches this account's tailscaled. The
// layer never runs it.
func (i *Instance) CLI() (protocol.CLI, error) {
	// Once more: the folder of the socket must still be only the user's. Then
	// nobody else can listen there, also while tailscaled does not run.
	if _, err := ipc.Path(i.cfg.Root, i.acc.ID); err != nil {
		return protocol.CLI{}, err
	}
	return cliOf(runtime.GOOS, i.cfg.Tailscaled, i.socket)
}

func cliOf(goos, tailscaled, socket string) (protocol.CLI, error) {
	if goos == "windows" {
		return protocol.CLI{Problem: protocol.CLIWindows}, nil
	}
	// The terminal is in another folder.
	tailscaled, err := filepath.Abs(tailscaled)
	if err != nil {
		return protocol.CLI{}, err
	}
	if socket, err = filepath.Abs(socket); err != nil {
		return protocol.CLI{}, err
	}
	program := filepath.Join(filepath.Dir(tailscaled), "tailscale")
	if fi, err := os.Stat(program); err != nil || !fi.Mode().IsRegular() || fi.Mode()&0o111 == 0 {
		return protocol.CLI{Problem: protocol.CLIMissing}, nil
	}
	return protocol.CLI{Program: program, Socket: socket}, nil
}
