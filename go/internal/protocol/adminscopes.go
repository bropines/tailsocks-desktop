package protocol

// MethodAdminRights asks what the OAuth client of a profile may do. It reads
// the client's own entry in the list of keys, only when the user wants to see
// this. Nothing is allowed or refused because of it: the server decides about
// each request. For other profiles it is an error.
const MethodAdminRights = "admin.rights" // AdminParams -> AdminRights

// AdminRight.Access
const (
	AdminAccessNone  = "none"
	AdminAccessRead  = "read"
	AdminAccessWrite = "write" // also read
	// These are if a scope that is not known here may cover it. The first one
	// can be read, and only changing it is not known.
	AdminAccessReadMore = "read_more"
	AdminAccessUnknown  = "unknown"
)

// AdminRights.Why: why the rights are not known. Then there are no Areas, and
// that does not mean that the client may do nothing.
const (
	AdminRightsNoID     = "no_id"     // neither the profile nor the secret has the client's ID
	AdminRightsNoScopes = "no_scopes" // the server did not list any
)

// AdminScope is what one scope is for, without ":read". One that is ReadOnly
// only exists with ":read".
type AdminScope struct {
	Scope    string `json:"scope"`
	ReadOnly bool   `json:"read_only,omitempty"`
}

// AdminScopes are those of AdminArea in Android's Capabilities.kt (a9dae8cc),
// in the same order. There is also AdminScopeAll for all of them.
func AdminScopes() []AdminScope {
	return []AdminScope{
		{Scope: "devices:core"},
		{Scope: "devices:routes"},
		{Scope: "devices:posture_attributes"},
		{Scope: "device_invites"},
		{Scope: "auth_keys"},
		{Scope: "oauth_keys"},
		{Scope: "api_access_tokens"},
		{Scope: "federated_keys"},
		{Scope: "dns"},
		{Scope: "policy_file"},
		{Scope: "users"},
		{Scope: "webhooks"},
		{Scope: "logs:configuration", ReadOnly: true},
		{Scope: "logs:network"},
		{Scope: "log_streaming"},
		{Scope: "feature_settings"},
		{Scope: "networking_settings"},
		{Scope: "account_settings"},
		{Scope: "services"},
	}
}

const (
	AdminScopeAll  = "all"
	AdminScopeRead = ":read" // at the end of a scope that can change nothing
)

const (
	// AdminClientCreate makes an OAuth client. It has no target, and needs
	// Client. AdminPlanned.After are exactly the scopes and then the tags that
	// will be sent: ask the user about each of them. Headscale does not have
	// it.
	AdminClientCreate = "client.create"

	// More of AdminWarning.Code
	AdminWarnClientForever = "client_forever" // it works until somebody revokes it
	AdminWarnClientWrites  = "client_writes"  // Count of its scopes can change something
	AdminWarnClientPower   = "client_power"   // it could get more rights, or take them from others
)

// AdminNewClient. Scopes are those of AdminScopes and AdminScopeAll, with or
// without AdminScopeRead. What another one already includes is left out. If it
// can change devices or auth keys, it needs tags.
type AdminNewClient struct {
	Description string   `json:"description"`
	Scopes      []string `json:"scopes"`
	Tags        []string `json:"tags,omitempty"`
}

type AdminRights struct {
	At  int64  `json:"at"`
	Why string `json:"why,omitempty"`
	// Areas are all that are known here, in the order of the admin console.
	Areas []AdminRight `json:"areas,omitempty"`
	// Other are the scopes that are not known here.
	Other []string `json:"other,omitempty"`
	// Tags: new auth keys of the client need some of them.
	Tags []string `json:"tags,omitempty"`
}

// AdminRight.Scope has no ":read".
type AdminRight struct {
	Scope  string `json:"scope"`
	Access string `json:"access"`
}
