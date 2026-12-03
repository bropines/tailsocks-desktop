package protocol

// MethodAdminHosted says what the tailnet knows about the services of an
// account's device. It asks the servers of the profiles and changes nothing, so
// call it only after the user's click. Changes are those of admin.go, with
// AdminChangeParams.Account.
const MethodAdminHosted = "admin.hosted" // AdminHostedParams -> AdminHosted

type AdminHostedParams struct {
	Account string   `json:"account"`
	Names   []string `json:"names,omitempty"` // such as svc:web
}

// AdminHosted is from the only profile that was certainly right: the device of
// the account is in its tailnet. Without Profile nothing is known. Problems are
// then why, and if there are none, no profile is for this tailnet.
type AdminHosted struct {
	Profile  string               `json:"profile,omitempty"`
	Name     string               `json:"name,omitempty"` // of the profile
	Writable bool                 `json:"writable,omitempty"`
	At       int64                `json:"at,omitempty"`
	Node     string               `json:"node,omitempty"` // the device's ID
	All      []string             `json:"all,omitempty"`  // the names in the tailnet, there may be others
	Services []AdminHostedService `json:"services,omitempty"`
	Problems []AdminHostedProblem `json:"problems,omitempty"`
}

// AdminHostedService.State. Anything else is not known.
const (
	AdminHostedMissing  = "missing"  // the tailnet does not have this service
	AdminHostedUnlisted = "unlisted" // the service does not list the device yet
	AdminHostedWaiting  = "waiting"  // the device is not approved
	AdminHostedApproved = "approved"
)

type AdminHostedService struct {
	Name    string        `json:"name"`
	State   string        `json:"state,omitempty"`
	Auto    bool          `json:"auto,omitempty"`    // a rule of the tailnet has approved it
	Service *AdminService `json:"service,omitempty"` // if it is in the tailnet
	Error   string        `json:"error,omitempty"`   // why State is not known
}

// AdminHostedProblem is a profile that could not be asked.
type AdminHostedProblem struct {
	Name  string `json:"name"`
	Error string `json:"error"`
}
