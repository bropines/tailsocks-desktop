package protocol

// The DERP regions of a policy. AdminPolicyModel has them as a form with the
// section derpMap and without fields, which AdminPolicyEdit refuses. Which ones Tailscale has is only known from an
// account of this computer that is a device of the profile's tailnet, and only
// while it is connected. Nothing is downloaded or measured for it.
const (
	// Both read the devices again if their list is old, like
	// AdminPolicyNames. They send nothing else.
	MethodAdminPolicyDERP = "admin.policy_derp" // AdminPolicyParams -> AdminPolicyDERP
	// AdminPolicyRegion only makes another text.
	MethodAdminPolicyRegion = "admin.policy_region" // AdminPolicyRegionParams -> AdminPolicyEdited
)

// AdminPolicyDERP.Why: why Tailscale's regions are not known. Then only those
// that the text excludes are listed, and no other one can be excluded.
const (
	AdminPolicyDERPHeadscale = "headscale" // it has its regions in its own configuration, so no edit is possible
	AdminPolicyDERPAccount   = "account"   // there is no such account, see Detail
	AdminPolicyDERPDevices   = "devices"   // so it is not known whose device an account is
	AdminPolicyDERPVersion   = "version"   // it is not clear which regions are the tailnet's own
)

type AdminPolicyDERP struct {
	// Issue: the text is no policy. There is nothing else in the answer.
	Issue *AdminPolicyIssue `json:"issue,omitempty"`
	// Line of the map in the text, if it is there.
	Line int `json:"line,omitempty"`
	// Lock is one of policy.DERPLock, or "unclear" for other sections, see
	// AdminPolicyModel.Unclear. Then no edit is possible.
	Lock string `json:"lock,omitempty"`
	// Omit: none of Tailscale's regions are used, so none are listed.
	Omit bool             `json:"omit,omitempty"`
	Why  *AdminPolicyNote `json:"why,omitempty"`
	// Account is the one that they are known from.
	Account string `json:"account,omitempty"`
	// Regions are Tailscale's. Own are those that the text has instead, or as
	// more. They can only be changed as text.
	Regions []AdminPolicyRegion `json:"regions,omitempty"`
	Own     []AdminPolicyRegion `json:"own,omitempty"`
}

// AdminPolicyRegion.Left: what is left without it. Empty is others of
// Tailscale's that are known.
const (
	AdminPolicyRegionOwn  = "own"  // only regions of the text
	AdminPolicyRegionNone = "none" // no known region, so it cannot be excluded
)

type AdminPolicyRegion struct {
	ID   string `json:"id"`
	Code string `json:"code,omitempty"`
	Name string `json:"name,omitempty"`
	// Servers of one that is not Known are not known either.
	Servers  int  `json:"servers,omitempty"`
	Known    bool `json:"known,omitempty"`
	Excluded bool `json:"excluded,omitempty"`
	// Odd: the text has something for it that is not known here.
	Odd  bool   `json:"odd,omitempty"`
	Line int    `json:"line,omitempty"`
	Left string `json:"left,omitempty"`
	// Homes are devices for which this is the home region now. They are only
	// those that the account sees, and the first ones. HomesMore are the rest.
	Homes     []string `json:"homes,omitempty"`
	HomesMore int      `json:"homes_more,omitempty"`
}

// AdminPolicyRegionParams. One that is not listed, or has
// AdminPolicyRegionNone, cannot be excluded. Refused.Code is then
// "region_unknown" or "last_region". If it has Homes or AdminPolicyRegionOwn,
// ask the user first.
type AdminPolicyRegionParams struct {
	Profile string `json:"profile"`
	Text    string `json:"text"`
	ID      string `json:"id"`
	// Exclude: otherwise it is used again.
	Exclude bool `json:"exclude,omitempty"`
}
