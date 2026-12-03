package supervisor

// needsLogs is what tailscaled says before it disconnects from a tailnet that
// requires its logs. TestNeedsLogs finds it in the source of the core.
const needsLogs = "tailnet requires logging to be enabled. Remove --no-logs-no-support from tailscaled command line."

// logsProblem explains needsLogs: nobody can remove that option here, because
// TailSocks never uploads logs. Everything else stays as it is.
func logsProblem(message string) string {
	if message != needsLogs {
		return message
	}
	return "this tailnet requires its devices to upload logs, which TailSocks never does, so it cannot be used here. " +
		"Its admin can turn network flow logs off"
}
