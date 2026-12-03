package protocol

// Methods to find out what is wrong. None of them changes anything. Nothing
// is sent anywhere: the app and the CLI only show the answers.
const (
	MethodLogs   = "diagnostics.logs"   // LogsParams -> LogsResult
	MethodCheck  = "diagnostics.check"  // CheckParams -> CheckResult; takes at most some seconds
	MethodReport = "diagnostics.report" // CheckParams -> ReportResult; the same
)

// Severities of a Health. A client must also show others.
const (
	SeverityHigh   = "high"
	SeverityMedium = "medium"
	SeverityLow    = "low"
)

// HealthLoginUnconfirmed is the Code of tailscaled's login-state while the
// account is connected: then it does not mean that a login is needed.
const HealthLoginUnconfirmed = "tailsocks-login-unconfirmed"

// Health is a warning of tailscaled, until it takes it back.
type Health struct {
	// Code stays the same in all versions, for example "no-derp-home". Those
	// of the control server begin with "control-health.".
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Text     string `json:"text"`
	// Since is a Unix time in seconds, or 0 if tailscaled does not say it.
	Since int64 `json:"since,omitempty"`
	// Connectivity says that connections may fail because of it.
	Connectivity bool `json:"connectivity,omitempty"`
}

// LogPos is a place in a log. Clients only pass it back. The zero one is the
// beginning of everything that is kept. It survives a rotation.
type LogPos struct {
	File   string `json:"file"`
	Offset int64  `json:"offset"`
}

// LogsParams asks for one part of a log. Without Before and After it is the
// newest one; then Before with LogsResult.Start goes back in time, part by
// part, and After with LogsResult.End reads what is new.
type LogsParams struct {
	ID     string  `json:"id,omitempty"` // an account, or "" for the layer's own log
	Before *LogPos `json:"before,omitempty"`
	After  *LogPos `json:"after,omitempty"`
	// Wait lets After wait some seconds for something new.
	Wait bool `json:"wait,omitempty"`
}

type LogsResult struct {
	// Lines are in the order of the file, so that texts of several lines can
	// be read. The parts come newest first.
	Lines []LogLine `json:"lines"`
	// Unfinished is a last line that is still being written. The next part
	// has it again, so show it but do not keep it.
	Unfinished *LogLine `json:"unfinished,omitempty"`

	Start LogPos `json:"start"`
	End   LogPos `json:"end"`
	// More says that there is more in the direction that was asked for. A
	// part with More may have no lines.
	More bool `json:"more,omitempty"`
	// Gap says that the given place is not kept any more. After After this is
	// the newest part, after Before there is nothing older.
	Gap bool `json:"gap,omitempty"`
}

// LogLine is safe to show: anything that is not normal text is written as
// something like \x1b. Keys and passwords are always hidden.
type LogLine struct {
	Text string `json:"text"`
	// Hidden is Text without private data, or "" if that is the same.
	Hidden string `json:"hidden,omitempty"`
}

// Private is the line without private data.
func (l LogLine) Private() string {
	if l.Hidden != "" {
		return l.Hidden
	}
	return l.Text
}

type CheckParams struct {
	// ClientVersion is that of the app or the CLI, to compare it with the
	// layer's.
	ClientVersion string `json:"client_version,omitempty"`
}

// States of a Check. What could not be checked is never ok.
const (
	CheckOK      = "ok"
	CheckProblem = "problem"
	CheckUnknown = "unknown"
)

type CheckResult struct {
	Checks []Check `json:"checks"`
}

type Check struct {
	Name    string `json:"name"` // what was checked, for example "ports"
	State   string `json:"state"`
	Account string `json:"account,omitempty"` // an ID, if it is about one account
	// Code is what was found, for a translation with Args.
	Code string            `json:"code"`
	Args map[string]string `json:"args,omitempty"`
	// Text and Advice are the same in English. Advice may be "".
	Text   string `json:"text"`
	Advice string `json:"advice,omitempty"`
}

// ReportResult is a text about this installation, always without private data.
type ReportResult struct {
	Text string `json:"text"`
}
