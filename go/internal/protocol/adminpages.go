package protocol

// The admin console: what waits for a person, the logs of a tailnet, and its
// services. See admin.go, also for how changes are made.
const (
	// MethodAdminAttention asks no server without Refresh: then it only uses
	// the lists in memory. With it, the lists are read one after the other.
	MethodAdminAttention = "admin.attention" // AdminListParams -> AdminAttention

	// A log is read when somebody asks for it, and the layer never keeps it.
	MethodAdminAuditLog = "admin.audit_log" // AdminLogParams -> AdminAuditLog
	MethodAdminFlowLog  = "admin.flow_log"  // AdminLogParams -> AdminFlowLog

	MethodAdminServices     = "admin.services"      // AdminListParams -> AdminServices
	MethodAdminServiceHosts = "admin.service_hosts" // AdminOneParams -> AdminServiceHosts
)

// AdminItem.Kind, the most urgent first. There may be others.
const (
	AdminWaitDevice   = "device_approval"
	AdminWaitUser     = "user_approval"
	AdminWaitRefused  = "credential_refused"
	AdminWaitOwn      = "credential_expiry" // At, also of one that has ended
	AdminWaitExpiry   = "device_expiry"     // At, also of one that has ended
	AdminWaitKey      = "key_expiry"        // At, also of one that has ended
	AdminWaitLock     = "lock_error"
	AdminWaitCopied   = "copied"
	AdminWaitRoutes   = "routes"
	AdminWaitOutdated = "update"
)

// AdminPart.Name, and where an AdminItem leads to.
const (
	AdminPartDevices    = "devices"
	AdminPartUsers      = "users"
	AdminPartKeys       = "keys"
	AdminPartCredential = "credential"
)

// AdminPart.Unknown: what the items do not cover. There may be others, which a
// client must not hide.
const (
	AdminUnsureMissing  = "missing"  // it was not read
	AdminUnsureOld      = "old"      // it may not be true any more, so it has no items
	AdminUnsurePartial  = "partial"  // entries are missing from the list
	AdminUnsureFailed   = "failed"   // the last request for it failed, see Error
	AdminUnsureApproval = "approval" // of some, nobody says if they are approved
	AdminUnsureRoutes   = "routes"   // of some devices, the routes are not known
	AdminUnsureServer   = "server"   // this kind of server never says all of it
)

type AdminAttention struct {
	Parts []AdminPart `json:"parts"`
	Items []AdminItem `json:"items"`
	Cut   int         `json:"cut,omitempty"` // items that are too many
}

// AdminPart is one of the lists. Only if Unknown is empty do no items mean
// that nothing waits.
type AdminPart struct {
	Name string `json:"name"`
	At   int64  `json:"at,omitempty"` // when the server said it
	// Until is when it becomes too old. Ask again then, without Refresh.
	Until   int64    `json:"until,omitempty"`
	Unknown []string `json:"unknown,omitempty"`
	Code    string   `json:"code,omitempty"` // of Error
	Error   string   `json:"error,omitempty"`
}

type AdminItem struct {
	Kind   string   `json:"kind"`
	Part   string   `json:"part"`
	ID     string   `json:"id,omitempty"`
	Name   string   `json:"name,omitempty"`
	At     int64    `json:"at,omitempty"`     // when something ends or has ended
	Routes []string `json:"routes,omitempty"` // those that wait
}

// AdminLogParams asks for a range of a log, the newest first. The layer stops
// at a limit of entries and of time: then the answer's From is later than this
// one, and the next call can go on with it as Until.
type AdminLogParams struct {
	Profile string `json:"profile"`
	From    int64  `json:"from"`            // Unix time
	Until   int64  `json:"until,omitempty"` // 0 is now
	// Only for the audit log. The server compares them.
	Actor  string `json:"actor,omitempty"`  // a part of a login or name, or an ID
	Target string `json:"target,omitempty"` // a part of what was changed
	Event  string `json:"event,omitempty"`  // TARGET.ACTION or TARGET.ACTION.PROPERTY
}

// AdminLogged is about the part of a log that was read.
type AdminLogged struct {
	From   int64 `json:"from"`
	Until  int64 `json:"until"`
	Unread int   `json:"unread,omitempty"` // entries that could not be understood
	// Cut are entries that are too many, the oldest ones. Nothing else is
	// missing between From and Until.
	Cut int `json:"cut,omitempty"`
}

type AdminAuditLog struct {
	Log     AdminLogged  `json:"log"`
	Entries []AdminEvent `json:"entries"`
}

// AdminEvent: Origin, ActorType, Action, Type and Property are the words of the
// API, and may be new. Addresses in its texts have only their host, and keys
// only their kind.
type AdminEvent struct {
	At        int64  `json:"at,omitempty"`
	Local     string `json:"local,omitempty"` // At in this computer's time zone
	Origin    string `json:"origin,omitempty"`
	Actor     string `json:"actor,omitempty"`
	ActorType string `json:"actor_type,omitempty"`
	Action    string `json:"action,omitempty"`
	Type      string `json:"type,omitempty"` // of the target
	Target    string `json:"target,omitempty"`
	Property  string `json:"property,omitempty"`
	Details   string `json:"details,omitempty"`
	Error     string `json:"error,omitempty"`
	// Changes are short. Cut counts those that are too many.
	Changes []AdminEventChange `json:"changes,omitempty"`
	Cut     int                `json:"cut,omitempty"`
}

// AdminEventChange: Path is empty for the whole value. A missing Before or
// After was not there.
type AdminEventChange struct {
	Path   string `json:"path,omitempty"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

type AdminFlowLog struct {
	Log   AdminLogged `json:"log"`
	Flows []AdminFlow `json:"flows"`
	// Collecting is the setting networkFlowLoggingOn now, if it is known.
	// Unless it is true, no flows do not mean that there was no traffic.
	Collecting *bool `json:"collecting,omitempty"`
}

// AdminFlow.Kind.
const (
	AdminFlowVirtual  = "virtual"  // between devices of the tailnet
	AdminFlowSubnet   = "subnet"   // with a subnet router
	AdminFlowExit     = "exit"     // through an exit node
	AdminFlowPhysical = "physical" // the encrypted packets themselves
)

// AdminFlow is one connection, as one device has counted it for some seconds.
type AdminFlow struct {
	At     int64  `json:"at"` // the end of these seconds, by the device's clock
	Local  string `json:"local"`
	Device string `json:"device"` // its name, or its ID
	Kind   string `json:"kind"`
	Proto  int    `json:"proto,omitempty"` // the number of the IP protocol
	Src    string `json:"src,omitempty"`
	Dst    string `json:"dst,omitempty"`
	Sent   uint64 `json:"sent,omitempty"` // bytes
	Got    uint64 `json:"got,omitempty"`
}

// More of AdminChangeParams.Action, each for one device.
const (
	AdminDeviceIPv4      = "device.ipv4"       // the new address in Value
	AdminDeviceResetName = "device.reset_name" // it gets its name from the device again
)

// More of AdminChangeParams.Action. The target is the service's name, such as
// "svc:web".
const (
	AdminServiceCreate    = "service.create" // no target, the name in Value, Service
	AdminServiceEdit      = "service.edit"   // Service
	AdminServiceRename    = "service.rename" // the new name in Value
	AdminServiceDelete    = "service.delete"
	AdminServiceApprove   = "service.approve"   // a device's ID in Value
	AdminServiceUnapprove = "service.unapprove" // a device's ID in Value
)

// More of AdminWarning.Code.
const (
	AdminWarnAnyPort = "any_port" // its devices may serve any port
	AdminWarnHosts   = "hosts"    // up to Count devices are approved for it

	AdminWarnHostsUnsure = "hosts_unsure" // it is not known which devices are approved for it

	AdminWarnLastHost = "last_host" // no other device is approved for it
)

type AdminServices struct {
	List     AdminListed    `json:"list"`
	Services []AdminService `json:"services"`
}

type AdminService struct {
	Name    string   `json:"name"`
	Display string   `json:"display,omitempty"`
	Comment string   `json:"comment,omitempty"`
	IPs     []string `json:"ips,omitempty"`
	Ports   []string `json:"ports"`
	Tags    []string `json:"tags"`
}

// AdminServiceParams are all that can be chosen about a service. An edit keeps
// what is not here, also what is new to us.
type AdminServiceParams struct {
	Display string   `json:"display,omitempty"`
	Comment string   `json:"comment,omitempty"`
	Ports   []string `json:"ports"` // such as tcp:443 or tcp:8000-8010
	Tags    []string `json:"tags,omitempty"`
	IP      string   `json:"ip,omitempty"` // only of a new one, IPv4
}

type AdminOneParams struct {
	Profile string `json:"profile"`
	ID      string `json:"id"`
}

type AdminServiceHosts struct {
	At     int64              `json:"at"`
	Unread int                `json:"unread,omitempty"`
	Hosts  []AdminServiceHost `json:"hosts"`
}

// AdminServiceHost: Approval and Configured are those of the API.
type AdminServiceHost struct {
	ID         string `json:"id"`
	Name       string `json:"name,omitempty"` // if the list of devices is in memory
	Approval   string `json:"approval,omitempty"`
	Approved   *bool  `json:"approved,omitempty"`
	Configured string `json:"configured,omitempty"`
}
