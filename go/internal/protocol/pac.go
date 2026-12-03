package protocol

const (
	MethodPAC    = "account.pac"     // AccountParams -> PAC
	MethodSetPAC = "account.set_pac" // PACParams -> {}
)

type PAC struct {
	On      bool     `json:"on"`
	Domains []string `json:"domains"`
	CGNAT   bool     `json:"cgnat"`
	URL     string   `json:"url,omitempty"`
	State   string   `json:"state"`
	Problem string   `json:"problem,omitempty"`
}

type PACParams struct {
	ID      string    `json:"id"`
	On      *bool     `json:"on,omitempty"`
	Domains *[]string `json:"domains,omitempty"`
	CGNAT   *bool     `json:"cgnat,omitempty"`
}
