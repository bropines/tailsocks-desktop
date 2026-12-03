package protocol

// MethodAccountCLI takes AccountParams and returns CLI. It starts nothing.
const MethodAccountCLI = "account.cli"

// Why there is no CLI. Others may come.
const (
	// CLIWindows: while tailscaled does not run, another user could make the
	// pipe, and then get everything that is sent to it. Patch 99j makes
	// tailscale.exe refuse such a pipe; until that is checked in Windows,
	// there is no command there.
	CLIWindows = "windows"
	CLIMissing = "missing" // the program is not next to tailscaled
)

// CLI is the `tailscale` program that was built together with this layer's
// tailscaled, and where this account's tailscaled listens while it runs. Both
// are full paths, and only there without a Problem.
type CLI struct {
	Program string `json:"program,omitempty"`
	Socket  string `json:"socket,omitempty"`
	Problem string `json:"problem,omitempty"` // one of CLI..., or ""
}
