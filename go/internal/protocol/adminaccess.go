package protocol

// The admin console: invitations to a tailnet, devices that are shared with
// others, and the services that tell Tailscale about devices (device posture).
// See admin.go, also for how changes are made. Headscale has none of these.
const (
	MethodAdminInvites = "admin.user_invites"   // AdminListParams -> AdminInvites
	MethodAdminShares  = "admin.device_invites" // AdminOneParams, with a device -> AdminShares
	MethodAdminPosture = "admin.posture"        // AdminListParams -> AdminPosture
)

// More of AdminChangeParams.Action. An invitation gets an email address or
// none in Value. With one, Tailscale sends an email. AdminApplied.Secret is the
// link of a new one, if the server makes one: whoever has it can accept it.
const (
	AdminInviteCreate = "invite.create" // no target, Value, and the role as the only one of Values
	AdminInviteResend = "invite.resend"
	AdminInviteDelete = "invite.delete"

	AdminShareCreate = "share.create" // a device, Value, and any of AdminAllowMany and AdminAllowExit in Values
	AdminShareResend = "share.resend" // an invitation, and its device in Value
	AdminShareDelete = "share.delete" // an invitation, and its device in Value

	AdminPostureCreate = "posture.create" // no target, Posture, and Secret
	AdminPostureEdit   = "posture.edit"   // Posture without a provider
	AdminPostureSecret = "posture.secret" // Secret
	AdminPostureDelete = "posture.delete"
)

// What an invitation to a device can also allow.
const (
	AdminAllowMany = "multi_use" // up to 1000 people can accept it
	AdminAllowExit = "exit_node" // they may use the device as their exit node
)

// More of AdminWarning.Code.
const (
	AdminWarnSendsEmail  = "sends_email"  // Tailscale sends an email to this address
	AdminWarnAnyoneLink  = "anyone_link"  // anyone who has the link can accept it
	AdminWarnInviteRole  = "invite_role"  // who accepts it gets rights in the admin console
	AdminWarnManyAccept  = "many_accept"  // see AdminAllowMany
	AdminWarnShareExit   = "share_exit"   // see AdminAllowExit
	AdminWarnAccepted    = "accepted"     // somebody may lose access to the device
	AdminWarnSecretMoves = "secret_moves" // Tailscale may send the old secret to another place
	AdminWarnChecksEnd   = "checks_end"   // rules that need its data may refuse devices
)

type AdminInvites struct {
	List    AdminListed   `json:"list"`
	Invites []AdminInvite `json:"invites"`
}

// AdminInvite is not accepted yet. It never has the link.
type AdminInvite struct {
	ID    string `json:"id"`
	Email string `json:"email,omitempty"` // empty if there is only a link
	Role  string `json:"role,omitempty"`
	Sent  int64  `json:"sent,omitempty"` // the last email
}

type AdminShares struct {
	At     int64        `json:"at"`
	Unread int          `json:"unread,omitempty"`
	Shares []AdminShare `json:"shares"`
}

// AdminShare is an invitation to one device. It never has the link. A bool
// that is missing is not known.
type AdminShare struct {
	ID       string `json:"id"`
	Email    string `json:"email,omitempty"` // empty if there is only a link
	Created  int64  `json:"created,omitempty"`
	Sent     int64  `json:"sent,omitempty"` // the last email
	Accepted *bool  `json:"accepted,omitempty"`
	By       string `json:"by,omitempty"` // who has accepted it
	Multi    *bool  `json:"multi,omitempty"`
	Exit     *bool  `json:"exit,omitempty"`
}

type AdminPosture struct {
	List         AdminListed        `json:"list"`
	Integrations []AdminIntegration `json:"integrations"`
}

// AdminIntegration never has the secret. Provider is the word of the API.
type AdminIntegration struct {
	ID string `json:"id"`
	AdminPostureParams
	Updated int64  `json:"updated,omitempty"`
	Synced  int64  `json:"synced,omitempty"` // the last time
	Error   string `json:"error,omitempty"`  // of the last time
	Hosts   *int   `json:"hosts,omitempty"`  // devices that the provider knows
	Matched *int   `json:"matched,omitempty"`
}

// AdminPostureParams: which of them a provider needs is up to the server.
type AdminPostureParams struct {
	Provider string `json:"provider,omitempty"`
	Cloud    string `json:"cloud,omitempty"` // a region or an address
	Client   string `json:"client,omitempty"`
	Tenant   string `json:"tenant,omitempty"`
}
