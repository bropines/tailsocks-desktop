package policy

import (
	"net/netip"
	"slices"
	"strings"
)

// Device is what the admin API says about a device. There is no place for
// keys.
type Device struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// The login of its owner. A device with tags has no owner, so for such a
	// device this is ignored.
	User          string   `json:"user,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	Addresses     []string `json:"addresses,omitempty"`
	OS            string   `json:"os,omitempty"`
	ClientVersion string   `json:"clientVersion,omitempty"`
	// Shared from another tailnet, whose policy says who its owner is.
	Shared     bool   `json:"shared,omitempty"`
	Authorized *bool  `json:"authorized,omitempty"`
	Online     *bool  `json:"online,omitempty"` // nil is not known
	LastSeen   string `json:"lastSeen,omitempty"`
	Expires    string `json:"expires,omitempty"`
	NoExpiry   bool   `json:"noExpiry,omitempty"`
	// nil means that they were not read.
	AdvertisedRoutes []string `json:"advertisedRoutes"`
	EnabledRoutes    []string `json:"enabledRoutes"`
}

// User is what the admin API says about a user. Type is "member" (or empty)
// or "shared". Headscale has no roles.
type User struct {
	Login string `json:"login"`
	Name  string `json:"name,omitempty"`
	Role  string `json:"role,omitempty"`
	Type  string `json:"type,omitempty"`
}

// Tailnet is what is known about the tailnet. A nil list was not read. That is
// not the same as an empty one, so whatever needs it is unknown.
type Tailnet struct {
	Headscale bool     `json:"headscale,omitempty"`
	Devices   []Device `json:"devices"`
	Users     []User   `json:"users"`
}

// EndpointKind says what Endpoint.Value is.
type EndpointKind string

const (
	// Device, or if it is nil the ID in Value.
	EndpointDevice EndpointKind = "device"
	// A login: any of the user's devices without tags. Their addresses are
	// not known here, so rules with addresses are unknown for it.
	EndpointUser EndpointKind = "user"
	// Any device that has only this tag.
	EndpointTag EndpointKind = "tag"
	// The device that has this address, or an address behind a subnet router.
	EndpointAddress EndpointKind = "address"
	// Only as a destination: the internet through exit nodes.
	EndpointInternet EndpointKind = "internet"
)

// Endpoint is one end of a connection.
type Endpoint struct {
	Kind   EndpointKind `json:"kind"`
	Value  string       `json:"value,omitempty"`
	Device *Device      `json:"device,omitempty"`
}

var (
	tailnetV4 = netip.MustParsePrefix("100.64.0.0/10")
	tailnetV6 = netip.MustParsePrefix("fd7a:115c:a1e0::/48")

	// privateRanges are not on the internet.
	privateRanges = []netip.Prefix{
		tailnetV4, netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("fc00::/7"),
	}
)

// within says if all of a prefix is in a range.
func within(p, r netip.Prefix) bool { return p.Bits() >= r.Bits() && r.Contains(p.Addr()) }

// A party is an endpoint with what is known about it.
type party struct {
	// An identity is a user or tags. If it is not known, selectors that need
	// it are unknown. If it is, a party with neither is nobody: an address
	// behind a router.
	identityKnown bool
	login         string // empty if it has tags
	tags          []string
	user          *User // from the list of users

	// All the addresses of a device. If they are not known, selectors with
	// addresses are unknown.
	addressesKnown bool
	addresses      []netip.Addr
	// The one that was asked about, if it was an address.
	exact netip.Addr

	shared   bool // from or in another tailnet
	outside  bool // an address that is not a device's
	stranger bool // an address that may be a device's, also a shared one's
	internet bool
}

// families says if a party can have addresses of IPv4 and IPv6.
func (p *party) families() (v4, v6 bool) {
	switch {
	case p.exact.IsValid():
		return p.exact.Is4(), !p.exact.Is4()
	case !p.addressesKnown:
		return true, true
	}
	for _, a := range p.addresses {
		v4, v6 = v4 || a.Is4(), v6 || !a.Is4()
	}
	return v4, v6
}

func (t *Tailnet) party(e Endpoint) (*party, *Reason) {
	switch e.Kind {
	case EndpointDevice:
		if e.Device != nil {
			return t.deviceParty(e.Device)
		}
		for i := range t.Devices {
			if e.Value != "" && t.Devices[i].ID == e.Value {
				return t.deviceParty(&t.Devices[i])
			}
		}
		return nil, reason(ReasonNoSuchDevice, e.Value)
	case EndpointUser:
		if e.Value == "" {
			return nil, reason(ReasonBadEndpoint, "")
		}
		p := &party{identityKnown: true, login: e.Value, user: t.user(e.Value)}
		p.shared = p.user != nil && p.user.Type == "shared"
		return p, nil
	case EndpointTag:
		if !strings.HasPrefix(e.Value, "tag:") {
			return nil, reason(ReasonBadEndpoint, e.Value)
		}
		return &party{identityKnown: true, tags: []string{e.Value}}, nil
	case EndpointAddress:
		return t.addressParty(e.Value)
	case EndpointInternet:
		return &party{identityKnown: true, internet: true}, nil
	}
	return nil, reason(ReasonBadEndpoint, string(e.Kind))
}

func (t *Tailnet) addressParty(s string) (*party, *Reason) {
	a, ok := parseAddress(strings.TrimSpace(s))
	if !ok {
		return nil, reason(ReasonBadEndpoint, s)
	}
	a = a.Unmap()
	var owner *Device
	for i := range t.Devices {
		if slices.Contains(parseAddresses(t.Devices[i].Addresses), a) {
			if owner != nil {
				return nil, reason(ReasonAmbiguousAddress, s)
			}
			owner = &t.Devices[i]
		}
	}
	if owner != nil {
		p, why := t.deviceParty(owner)
		if why == nil {
			p.exact = a
		}
		return p, why
	}
	p := &party{addressesKnown: true, addresses: []netip.Addr{a}, exact: a}
	if t.Devices != nil && !tailnetV4.Contains(a) && !tailnetV6.Contains(a) {
		p.outside, p.identityKnown = true, true
	} else {
		p.stranger = true
	}
	return p, nil
}

func (t *Tailnet) deviceParty(d *Device) (*party, *Reason) {
	p := d.party()
	p.user = t.user(p.login)
	return p, nil
}

// party has no user yet.
func (d *Device) party() *party {
	p := &party{
		identityKnown: true, tags: d.Tags, shared: d.Shared,
		addresses: parseAddresses(d.Addresses),
	}
	p.addressesKnown = len(p.addresses) > 0 && len(p.addresses) == len(d.Addresses)
	if len(d.Tags) == 0 {
		p.login, p.identityKnown = d.User, d.User != ""
	}
	return p
}

func parseAddresses(list []string) []netip.Addr {
	var out []netip.Addr
	for _, s := range list {
		// Headscale and some versions of the API write 100.64.0.1/32.
		if prefix, ok := parsePrefix(s); ok && prefix.IsSingleIP() {
			out = append(out, prefix.Addr().Unmap())
		} else if a, ok := parseAddress(s); ok {
			out = append(out, a.Unmap())
		}
	}
	return out
}

func (t *Tailnet) user(login string) *User {
	for i := range t.Users {
		if login != "" && strings.EqualFold(t.Users[i].Login, login) {
			return &t.Users[i]
		}
	}
	return nil
}

// sameLogin compares a user in a policy with a login. Headscale writes a local
// user as "name@", and takes the name, the email address or the provider's
// name for the same user. Which of them belong together is not known here.
func sameLogin(word, login string, headscale bool) Answer {
	if strings.EqualFold(word, login) {
		return Yes
	}
	if !headscale {
		return No
	}
	wordName, wordLocal := strings.CutSuffix(word, "@")
	loginName, loginLocal := strings.CutSuffix(login, "@")
	wordLocal = wordLocal || !strings.Contains(word, "@")
	loginLocal = loginLocal || !strings.Contains(login, "@")
	switch {
	case wordLocal && loginLocal && strings.EqualFold(wordName, loginName):
		return Yes
	case wordLocal && loginLocal:
		return No
	}
	return Unknown
}
