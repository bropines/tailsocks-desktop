package protocol

// MethodExtraArgs changes tailscaled's settings once, with arguments like
// those of "tailscale up". tailscaled keeps the settings, and nothing keeps
// the arguments. What has a setting that asks first can only be turned off
// here. That is not all that opens something: "--shields-up=false" lets
// incoming connections in again, without a question, like the switch in the
// settings. Nothing is restarted.
const MethodExtraArgs = "account.extra_args" // ExtraArgsParams -> ExtraArgsResult

type ExtraArgsParams struct {
	ID   string `json:"id"`
	Args string `json:"args"` // as in a shell
}

// ExtraArgsResult: a wrong argument costs only itself, and the others are
// applied. If tailscaled refuses them, the answer is an error and nothing
// changes.
type ExtraArgsResult struct {
	Applied  []string          `json:"applied"` // like "--shields-up"
	Problems []ExtraArgProblem `json:"problems"`
}

// Codes of an ExtraArgProblem. A client must accept others, and then show
// Detail.
const (
	ExtraSecret      = "secret"      // there is a key or a secret, so nothing was applied
	ExtraUnknown     = "unknown"     // there is no such argument
	ExtraNotFlag     = "not_flag"    // it does not begin with "-"; Detail is its number
	ExtraNeedsValue  = "needs_value" // a value is missing
	ExtraBadValue    = "bad_value"   // Detail says why
	ExtraSyntax      = "syntax"      // of quotes and backslashes, see Detail; nothing was applied
	ExtraElsewhere   = "elsewhere"   // Detail is one of the places
	ExtraUnsupported = "unsupported" // Detail says why
)

// Places of ExtraElsewhere. A client must accept others.
const (
	PlaceOffers     = "offers"     // MethodSetNodeOptions
	PlaceProtection = "protection" // the kill switch
	PlaceAccount    = "account"    // its names
	PlaceAdd        = "add"        // where an account is added
	PlaceExitNode   = "exit_node"
)

// ExtraArgProblem repeats what was entered only in Detail of ExtraBadValue.
type ExtraArgProblem struct {
	Arg    string `json:"arg,omitempty"` // like "--ssh", or "" if it has no name
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}
