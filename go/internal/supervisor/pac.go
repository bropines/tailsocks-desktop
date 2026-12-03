package supervisor

import "fmt"

// PreparePAC closes the reserved port to every tailnet before a PAC listener
// can serve anything. It fails if that policy cannot be confirmed.
func (i *Instance) PreparePAC(port int) error {
	if i.cfg.Follows != nil {
		if err := i.cfg.Follows(); err != nil {
			return fmt.Errorf("cannot confirm tailnet protection: %w", err)
		}
	}
	if err := i.cfg.closeAndWait(nil, func() error { return nil }); err != nil {
		return fmt.Errorf("cannot close PAC port to the tailnets: %w", err)
	}
	return portFree("port of the PAC file", port)
}
