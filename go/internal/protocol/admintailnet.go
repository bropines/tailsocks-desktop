package protocol

// The admin console: the DNS, the settings and the webhooks of a tailnet. See
// admin.go, also for how changes are made. Headscale has only a part of the
// settings, which can be read. The rest is in its configuration file.
const (
	MethodAdminDNS      = "admin.dns"      // AdminListParams -> AdminDNS
	MethodAdminSettings = "admin.settings" // AdminListParams -> AdminSettings
	MethodAdminWebhooks = "admin.webhooks" // AdminListParams -> AdminWebhooks
)

// AdminTailnet is the target of changes that are for the whole tailnet.
const AdminTailnet = "tailnet"

// More of AdminChangeParams.Action, each with one target, except for a new
// webhook. A Value that is a bool is "true" or "false".
const (
	AdminDNSServers  = "dns.servers"  // AdminTailnet, all of them in Resolvers
	AdminDNSSplit    = "dns.split"    // a domain, with its Resolvers. Without any, it is removed
	AdminDNSSearch   = "dns.search"   // AdminTailnet, all domains in Values
	AdminDNSMagic    = "dns.magic"    // AdminTailnet, Value
	AdminDNSOverride = "dns.override" // AdminTailnet, Value

	AdminSettingSet = "setting.set" // AdminSetting.Name, Value

	// AdminApplied.Secret is the webhook's secret after these two.
	AdminWebhookCreate = "webhook.create" // no target, the URL in Value, Provider, and the events in Values
	AdminWebhookRotate = "webhook.rotate"
	AdminWebhookEvents = "webhook.events" // all events in Values
	AdminWebhookTest   = "webhook.test"
	AdminWebhookDelete = "webhook.delete"
)

// More of AdminWarning.Code.
const (
	AdminWarnDNSNone     = "dns_none"     // devices may have no nameserver any more
	AdminWarnMagicOff    = "magic_off"    // names of devices do not work any more
	AdminWarnMagicNeeds  = "magic_needs"  // MagicDNS needs a nameserver
	AdminWarnOpens       = "opens"        // it lets more in, or for longer
	AdminWarnCollects    = "collects"     // Tailscale collects more
	AdminWarnPublic      = "public"       // names of devices get into public logs
	AdminWarnPolicyOwner = "policy_owner" // who should change the access policy
	AdminWarnSends       = "sends"        // Tailscale sends events to this server
	AdminWarnOldSecret   = "old_secret"   // the old secret stops working
)

type AdminDNS struct {
	List AdminListed `json:"list"`
	DNS  AdminDNSAll `json:"dns"`
}

// AdminDNSAll: a bool that is missing is not known.
type AdminDNSAll struct {
	Servers  []AdminResolver `json:"servers"`
	Split    []AdminSplit    `json:"split"` // sorted
	Search   []string        `json:"search"`
	Magic    *bool           `json:"magic,omitempty"`
	Override *bool           `json:"override,omitempty"` // instead of a device's own nameservers
}

type AdminSplit struct {
	Domain  string          `json:"domain"`
	Servers []AdminResolver `json:"servers"`
}

type AdminResolver struct {
	Address string `json:"address"` // an IP address, or a URL of DNS over HTTPS
	// ExitNode: it is also used with an exit node. In a change, a missing one
	// stays as it is.
	ExitNode *bool `json:"exit_node,omitempty"`
}

type AdminSettings struct {
	List AdminListed `json:"list"`
	// Settings are those that are known. Others are not shown as "off".
	Settings []AdminSetting `json:"settings"`
}

// AdminSetting: Name is the one of the API.
type AdminSetting struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type AdminWebhooks struct {
	List     AdminListed    `json:"list"`
	Webhooks []AdminWebhook `json:"webhooks"`
}

// AdminWebhook never has the secret. Nor does it have the whole URL: with some
// services, whoever knows that can post there.
type AdminWebhook struct {
	ID       string   `json:"id"`
	Host     string   `json:"host,omitempty"`
	Provider string   `json:"provider,omitempty"` // empty for plain JSON
	Creator  string   `json:"creator,omitempty"`
	Created  int64    `json:"created,omitempty"`
	Events   []string `json:"events"`
}
