package protocol

// The admin console: devices, users and keys of a tailnet, through the admin
// API of Tailscale or of a Headscale. Only the layer speaks with them, and only
// when a client asks, except for MethodAdminChecks. A profile is one tailnet
// with one credential.
//
// No token, key or client secret is ever in the answer of a call, and none is
// in the snapshot. The only exceptions are a new auth key, a new API key of a
// Headscale, the new secret of a webhook or an OAuth client, and the link of a
// new invitation, each in the one answer of the call that made it. The layer keeps no copy of them.
const (
	MethodAdminProfiles      = "admin.profiles"       // {} -> AdminProfiles; asks no server
	MethodAdminProfileSave   = "admin.profile_save"   // AdminProfileParams -> AdminProfiles
	MethodAdminProfileRemove = "admin.profile_remove" // AdminParams -> AdminProfiles; also its secret
	MethodAdminSecret        = "admin.secret"         // AdminSecretParams -> AdminProfiles
	MethodAdminAllow         = "admin.allow"          // AdminAllowParams -> AdminProfiles; see AdminAsk

	MethodAdminDevices = "admin.devices" // AdminListParams -> AdminDevices
	MethodAdminUsers   = "admin.users"   // AdminListParams -> AdminUsers
	MethodAdminKeys    = "admin.keys"    // AdminListParams -> AdminKeys

	// A change has two steps. AdminPreview reads everything again and says
	// what would change. It changes nothing. After the user's yes to exactly
	// that, AdminApply changes the next target of this plan, if nothing about
	// it has changed meanwhile. Call it until Left is 0. Nothing is ever sent
	// twice: if the result is AdminUnknown, look at the server again.
	MethodAdminPreview = "admin.preview" // AdminChangeParams -> AdminPreview
	MethodAdminApply   = "admin.apply"   // AdminApplyParams -> AdminApplied

	MethodAdminJournal = "admin.journal" // {} -> AdminJournal

	// MethodAccountVersion finds the version of an account's device, which its
	// tailscaled does not know, in the devices of a fitting profile. Without
	// one it asks nobody and the answer is empty.
	MethodAccountVersion = "account.version" // DeviceParams -> AdminVersion
)

// Error codes of these methods. Clients must expect others.
const (
	CodeAdminAsk          = "admin_ask"          // see AdminProfile.Ask
	CodeAdminNoSecret     = "admin_no_secret"    // enter the token or key again
	CodeAdminReadOnly     = "admin_read_only"    // the profile may change nothing
	CodeAdminUnauthorized = "admin_unauthorized" // 401
	CodeAdminPlan         = "admin_plan"         // 402, not in Tailscale's plan
	CodeAdminForbidden    = "admin_forbidden"    // 403
	CodeAdminMissing      = "admin_missing"      // 404
	CodeAdminConflict     = "admin_conflict"     // 409 and 412
	CodeAdminInvalid      = "admin_invalid"      // 400 and 422
	CodeAdminLimited      = "admin_limited"      // 429
	CodeAdminServer       = "admin_server"       // 5xx
	CodeAdminRedirect     = "admin_redirect"     // it leads elsewhere, and was not followed
	CodeAdminNoAnswer     = "admin_no_answer"
	CodeAdminUnclear      = "admin_unclear"     // the answer makes no sense
	CodeAdminVersion      = "admin_version"     // no Headscale that is supported
	CodeAdminUnsupported  = "admin_unsupported" // this server cannot do it
	CodeAdminChanged      = "admin_changed"     // the plan is not true any more
)

// AdminProfile.Kind.
const (
	AdminToken     = "tailscale_token" // a Tailscale API access token
	AdminOAuth     = "tailscale_oauth" // a Tailscale OAuth client
	AdminHeadscale = "headscale"       // a Headscale and its API key
)

type AdminParams struct {
	Profile string `json:"profile"` // its ID
}

// AdminProfileParams makes a profile, or replaces one. If it then belongs to
// another server, tailnet or client, its secret is forgotten.
type AdminProfileParams struct {
	Profile  string `json:"profile,omitempty"` // empty for a new one
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	URL      string `json:"url,omitempty"`       // only of a Headscale
	Tailnet  string `json:"tailnet,omitempty"`   // only of Tailscale; empty for the credential's own
	ClientID string `json:"client_id,omitempty"` // only of an OAuth client
	// Writable: without it the layer refuses to send any change.
	Writable bool `json:"writable,omitempty"`
	// Via is the account whose proxy all requests use, AdminViaSocks, or "" for
	// a direct connection. A direct one uses the proxy variables of the layer.
	Via string `json:"via,omitempty"`
	// SocksAddress is host:port, and SocksUser the name for it, or "". They are
	// only for AdminViaSocks. See MethodAdminSocksPassword for the password.
	SocksAddress string `json:"socks_address,omitempty"`
	SocksUser    string `json:"socks_user,omitempty"`
	// KeepSecret keeps the profile's token and proxy password in the system's
	// password store (F130), too. Off for a new profile. Absent changes
	// nothing; false deletes what the store holds.
	KeepSecret *bool `json:"keep_secret,omitempty"`
}

// AdminSecretParams sets a profile's secret. An empty one removes it.
type AdminSecretParams struct {
	Profile string `json:"profile"`
	Secret  string `json:"secret,omitempty"` // never in a file or a log, and never sent back
}

// AdminAllowParams is the user's yes to AdminProfile.Ask, until something
// about it changes or the layer ends.
type AdminAllowParams struct {
	Profile string `json:"profile"`
	Key     string `json:"key"` // AdminAsk.Key
}

type AdminProfiles struct {
	Profiles []AdminProfile `json:"profiles"`
	// Lasting says that secrets stay when the layer ends. Now they do not.
	Lasting bool `json:"lasting,omitempty"`
	// Left is a warning, only in the answer to a removal or to turning the
	// password store off: the stored secret could not be deleted, and what to
	// delete by hand. The profile is removed, or the setting is off, anyway.
	Left string `json:"left,omitempty"`
}

type AdminProfile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	URL      string `json:"url,omitempty"`
	Tailnet  string `json:"tailnet,omitempty"`
	ClientID string `json:"client_id,omitempty"`
	Writable bool   `json:"writable,omitempty"`
	Via      string `json:"via,omitempty"`

	Secret bool   `json:"secret,omitempty"` // the layer has it
	Proxy  string `json:"proxy,omitempty"`  // its own, or of a direct connection, without a name and password
	// Problem says why no request can be sent.
	Problem string `json:"problem,omitempty"`
	// Ask: no request is sent before the user has answered this question.
	Ask *AdminAsk `json:"ask,omitempty"`
	// Checks is only there if they are on.
	Checks *AdminChecks `json:"checks,omitempty"`

	SocksAddress  string `json:"socks_address,omitempty"`
	SocksUser     string `json:"socks_user,omitempty"`
	SocksPassword bool   `json:"socks_password,omitempty"` // the layer has it
	// KeepSecret: the secrets are also in the system's password store.
	KeepSecret bool `json:"keep_secret,omitempty"`
}

// AdminAsk says what is risky about the profile's way to its server.
type AdminAsk struct {
	Key string `json:"key"`
	// Guards are accounts whose kill switch protects an exit node, or may
	// protect one. The requests would not go through any of them.
	Guards []AdminGuard `json:"guards,omitempty"`
	// Plain: the secret would cross the internet without encryption.
	Plain bool `json:"plain,omitempty"`
}

type AdminGuard struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AdminListParams: without Refresh, an older list is fine if there is one.
type AdminListParams struct {
	Profile string `json:"profile"`
	Refresh bool   `json:"refresh,omitempty"`
}

// AdminListed is about a list. The texts in a list come from the server and
// from other people. They are short, have no control characters, and can only
// be shown.
type AdminListed struct {
	At     int64  `json:"at"`               // when it was read, Unix time
	Unread int    `json:"unread,omitempty"` // entries that could not be understood
	Cut    int    `json:"cut,omitempty"`    // entries that are too many
	Server string `json:"server,omitempty"` // the version of a Headscale
	// Actions are the changes that this server knows. The profile and its
	// credential may still not allow them.
	Actions []string `json:"actions"`
	// KeyOwner: a new auth key without tags needs a user.
	KeyOwner bool `json:"key_owner,omitempty"`
}

type AdminDevices struct {
	List    AdminListed   `json:"list"`
	Devices []AdminDevice `json:"devices"`
}

// AdminDevice: a bool or a time that is missing is not known.
type AdminDevice struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`               // in MagicDNS, maybe with its domain
	Hostname     string   `json:"hostname,omitempty"` // what the device calls itself
	IPs          []string `json:"ips,omitempty"`
	User         string   `json:"user,omitempty"` // nobody owns a device with tags
	OS           string   `json:"os,omitempty"`
	Version      string   `json:"version,omitempty"`
	Update       bool     `json:"update,omitempty"` // there is a newer version
	Created      int64    `json:"created,omitempty"`
	Online       *bool    `json:"online,omitempty"`
	LastSeen     int64    `json:"last_seen,omitempty"`
	KeyExpiry    int64    `json:"key_expiry,omitempty"`
	NeverExpires bool     `json:"never_expires,omitempty"`
	Authorized   *bool    `json:"authorized,omitempty"`
	External     bool     `json:"external,omitempty"` // of another tailnet
	Ephemeral    bool     `json:"ephemeral,omitempty"`
	Copied       bool     `json:"copied,omitempty"` // several computers use its key
	LockError    string   `json:"lock_error,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	// Advertised and Enabled are routes. Both are missing if they are not
	// known, and empty if there are none.
	Advertised *[]string `json:"advertised,omitempty"`
	Enabled    *[]string `json:"enabled,omitempty"`
	// Own is the name of the account that is this device. Exit is the name of
	// the one that has selected it as its exit node.
	Own  string `json:"own,omitempty"`
	Exit string `json:"exit,omitempty"`
}

type AdminUsers struct {
	List  AdminListed `json:"list"`
	Users []AdminUser `json:"users"`
}

// AdminUser: Role, Status and Type are those of the API, and may be new.
type AdminUser struct {
	ID       string `json:"id"`
	Login    string `json:"login"`
	Name     string `json:"name,omitempty"`
	Role     string `json:"role,omitempty"`
	Status   string `json:"status,omitempty"`
	Type     string `json:"type,omitempty"`
	Devices  *int   `json:"devices,omitempty"`
	LastSeen int64  `json:"last_seen,omitempty"`
	Online   *bool  `json:"online,omitempty"`
	// Own: the credential acts as this user, or an account is logged in as it.
	Own bool `json:"own,omitempty"`
}

type AdminKeys struct {
	List AdminListed `json:"list"`
	Keys []AdminKey  `json:"keys"`
}

// AdminKey never has the key itself.
type AdminKey struct {
	ID            string   `json:"id"`
	Type          string   `json:"type,omitempty"` // auth, api, client, federated or a new one
	Description   string   `json:"description,omitempty"`
	User          string   `json:"user,omitempty"` // an ID or a name
	Created       int64    `json:"created,omitempty"`
	Expires       int64    `json:"expires,omitempty"`
	Revoked       int64    `json:"revoked,omitempty"`
	Invalid       bool     `json:"invalid,omitempty"`
	Reusable      bool     `json:"reusable,omitempty"`
	Ephemeral     bool     `json:"ephemeral,omitempty"`
	Preauthorized bool     `json:"preauthorized,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	Scopes        []string `json:"scopes,omitempty"`
	Own           bool     `json:"own,omitempty"` // the profile itself uses it
}

// AdminChangeParams.Action. The comments say what else is needed. Those that
// are not for one target or none take several.
const (
	AdminDeviceApprove    = "device.approve"
	AdminDeviceUnapprove  = "device.unapprove"
	AdminDeviceExpire     = "device.expire"
	AdminDeviceDelete     = "device.delete"
	AdminDeviceNoExpiry   = "device.no_expiry"
	AdminDeviceExpiry     = "device.expiry"
	AdminDeviceAddTags    = "device.add_tags"    // Values
	AdminDeviceRemoveTags = "device.remove_tags" // Values
	AdminDeviceSetTags    = "device.set_tags"    // Values
	AdminDeviceRename     = "device.rename"      // one target, Value
	AdminDeviceRoutes     = "device.routes"      // one target, all routes to enable in Values

	AdminUserApprove = "user.approve"
	AdminUserSuspend = "user.suspend"
	AdminUserRestore = "user.restore"
	AdminUserDelete  = "user.delete"
	AdminUserRole    = "user.role"   // one target, Value
	AdminUserRename  = "user.rename" // one target, Value
	AdminUserCreate  = "user.create" // no target, the name in Value

	AdminKeyRevoke = "key.revoke"
	AdminKeyCreate = "key.create" // no target, Key
)

type AdminChangeParams struct {
	Profile string       `json:"profile"`
	Action  string       `json:"action"`
	Targets []string     `json:"targets,omitempty"` // IDs
	Value   string       `json:"value,omitempty"`
	Values  []string     `json:"values,omitempty"`
	Key     *AdminNewKey `json:"key,omitempty"`

	Resolvers []AdminResolver `json:"resolvers,omitempty"`
	Provider  string          `json:"provider,omitempty"` // AdminWebhook.Provider

	Service *AdminServiceParams `json:"service,omitempty"`
	Posture *AdminPostureParams `json:"posture,omitempty"`
	// Secret is one of Posture. It is never in a file or a log, and never sent
	// back.
	Secret string `json:"secret,omitempty"`

	Client *AdminNewClient `json:"client,omitempty"`
	// Account is only for "service.…": the change is for a service of this
	// account's device, so the device must be in the profile's tailnet, and only
	// this device can be approved. It is checked again before anything is sent.
	Account string `json:"account,omitempty"`

	Register *AdminRegister `json:"register,omitempty"`
	// Days is how long a new key of a Headscale itself is valid, from 1 to 365.
	Days int `json:"days,omitempty"`
}

type AdminNewKey struct {
	Description   string   `json:"description,omitempty"`
	Days          int      `json:"days"` // from 1 to 90
	Reusable      bool     `json:"reusable,omitempty"`
	Ephemeral     bool     `json:"ephemeral,omitempty"`
	Preauthorized bool     `json:"preauthorized,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	User          string   `json:"user,omitempty"` // an ID, see AdminListed.KeyOwner
}

// AdminPlanned.Skip: why a target is left alone. There may be others.
const (
	AdminSkipUnchanged = "unchanged" // it already is like that
	AdminSkipExternal  = "external"  // it belongs to another tailnet
	AdminSkipLastTag   = "last_tag"  // it would have no tag any more
	AdminSkipGone      = "gone"
	AdminSkipOwnKey    = "own_key"  // the profile uses it
	AdminSkipOwnUser   = "own_user" // see AdminUser.Own
	AdminSkipOwner     = "owner"    // only Tailscale's website can change the owner
	AdminSkipRoutes    = "routes"   // its routes are not known
)

// AdminWarning.Code. There may be others, which a client must not hide.
const (
	AdminWarnSelf      = "this_device"  // Account is this device
	AdminWarnExit      = "exit_node"    // Account has selected it as its exit node
	AdminWarnUnsure    = "unsure"       // it is not known whether it is the device or the exit node of Account
	AdminWarnOwner     = "loses_owner"  // a device with tags has no owner, and this cannot be undone here
	AdminWarnNoTags    = "no_tags"      // it loses its last tag
	AdminWarnExitOff   = "exit_off"     // nobody can use it as an exit node any more
	AdminWarnExitOn    = "exit_on"      // others may send all their traffic through it
	AdminWarnDevices   = "user_devices" // Count devices of the user are affected
	AdminWarnPower     = "power"        // the user gets an admin's rights
	AdminWarnNoPower   = "no_power"     // and loses them
	AdminWarnOpenKey   = "open_key"     // reusable, and its devices need no approval
	AdminWarnUntagged  = "untagged_key" // its devices belong to the user
	AdminWarnReusable  = "reusable_key" // whoever uses the key cannot add devices any more
	AdminWarnProgram   = "program_key"  // programs that use it stop working
	AdminWarnMaybeSelf = "maybe_own"    // it could be the user whose credential this is
)

type AdminPreview struct {
	// Plan is for AdminApply. It is empty if nothing would change.
	Plan    string         `json:"plan,omitempty"`
	Action  string         `json:"action"`
	Targets []AdminPlanned `json:"targets"`
}

type AdminPlanned struct {
	ID       string         `json:"id,omitempty"` // not of something new
	Name     string         `json:"name"`
	Before   []string       `json:"before,omitempty"`
	After    []string       `json:"after,omitempty"`
	Skip     string         `json:"skip,omitempty"`
	Warnings []AdminWarning `json:"warnings,omitempty"`

	Register *AdminRegistering `json:"register,omitempty"`
}

type AdminWarning struct {
	Code    string `json:"code"`
	Account string `json:"account,omitempty"` // its name
	Count   int    `json:"count,omitempty"`
}

type AdminApplyParams struct {
	Profile string `json:"profile"`
	Plan    string `json:"plan"`
}

// AdminResult.Result. A client must take any other one for AdminUnknown.
const (
	AdminDone    = "done"   // the server has accepted it
	AdminFailed  = "failed" // nothing was changed
	AdminUnknown = "unknown"
	AdminNotSent = "not_sent"
)

type AdminApplied struct {
	// Results are those of this call. After an error that the others would
	// have too, they are there as well, with AdminNotSent.
	Results []AdminResult `json:"results"`
	Left    int           `json:"left,omitempty"`
	// Secret is the new auth key, secret or link. No other answer ever has it.
	// It can also be there with AdminUnknown.
	Secret string `json:"secret,omitempty"`
}

type AdminResult struct {
	ID     string `json:"id,omitempty"`
	Name   string `json:"name"`
	Result string `json:"result"`
	// Checked: the server also shows the new state.
	Checked bool   `json:"checked,omitempty"`
	Code    string `json:"code,omitempty"` // of the error
	Error   string `json:"error,omitempty"`
	// Device is the name and address of one that was let in, as the server says.
	Device string `json:"device,omitempty"`
}

// AdminJournal has the changes that this computer has tried, the newest first.
type AdminJournal struct {
	Entries []AdminEntry `json:"entries"`
	Problem string       `json:"problem,omitempty"` // why some are missing
}

// AdminEntry has no secrets. If the layer ended during a change, its result is
// AdminUnknown.
type AdminEntry struct {
	At      int64  `json:"at"`
	Profile string `json:"profile"` // its name then
	Action  string `json:"action"`
	Target  string `json:"target"`
	ID      string `json:"id,omitempty"` // of the target
	Before  string `json:"before,omitempty"`
	After   string `json:"after,omitempty"`
	Result  string `json:"result"`
	Error   string `json:"error,omitempty"`
	Request string `json:"request,omitempty"` // the server's ID for it
}

type AdminVersion struct {
	Version string `json:"version,omitempty"`
	At      int64  `json:"at,omitempty"`      // when the server said it
	Profile string `json:"profile,omitempty"` // its name
}
