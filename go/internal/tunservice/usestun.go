//go:build !windows

package tunservice

// UsesTUN reports whether a tailscaled with these arguments, the program's
// name first, changes the system's network. It is true if that is not
// certain. The macOS side of the service uses it (tunmac).
func UsesTUN(args []string) bool { return usesTUN(args) }
