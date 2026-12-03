package protocol

const (
	MethodTrustedNetwork    = "account.trusted_network"     // AccountParams -> TrustedNetwork
	MethodSetTrustedNetwork = "account.set_trusted_network" // TrustedNetworkParams -> {}
)

// TrustedNetwork is the current reading and this account's choices. Empty Key
// means the current network is unknown; Problem explains a failed reading.
type TrustedNetwork struct {
	On             bool     `json:"on"`
	Networks       []string `json:"networks"`
	Key            string   `json:"key,omitempty"`
	Name           string   `json:"name,omitempty"`
	Source         string   `json:"source,omitempty"`
	FallbackReason string   `json:"fallback_reason,omitempty"`
	Problem        string   `json:"problem,omitempty"`
	ActionProblem  string   `json:"action_problem,omitempty"`
	Trusted        bool     `json:"trusted"`
}

type TrustedNetworkParams struct {
	ID       string    `json:"id"`
	On       *bool     `json:"on,omitempty"`
	Networks *[]string `json:"networks,omitempty"`
}
