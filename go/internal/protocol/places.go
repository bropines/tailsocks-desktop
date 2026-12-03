package protocol

// MethodAccountPlaces asks where the devices are, and what they route. The
// maps of the tailnet and of the exit nodes need it, and only while one is
// open: locations and routes hardly ever change, so a client asks once and
// again when the devices change.
const MethodAccountPlaces = "account.places" // AccountParams -> Places

// Limits of what a device may say about itself. The layer cuts what is longer.
const (
	MaxPlaceRoutes = 64 // routes of one device
	MaxPlaceText   = 64 // characters of a city, a country or a code
)

// Places has only the devices that say something: routes of a subnet, or a
// place. Everything about a device is the control server's word, and a device
// of another user can choose its own words, so a client only shows them as
// text.
type Places struct {
	Devices []DevicePlace `json:"devices"`
}

type DevicePlace struct {
	ID string `json:"id"` // stable node ID
	// Routes are the subnets that the device may route: what it is allowed
	// besides its own addresses, and not the routes of an exit node. They are
	// sorted, and at most MaxPlaceRoutes.
	Routes []string `json:"routes,omitempty"`
	// RoutesMore is how many more routes there are than Routes has.
	RoutesMore int       `json:"routes_more,omitempty"`
	Location   *Location `json:"location,omitempty"`
}

// Location is what a device says about where it is. Mullvad's exit nodes say
// it; most others say nothing. A latitude and a longitude that are both 0, or
// outside the earth, are not a place and are left out.
type Location struct {
	Country     string  `json:"country,omitempty"`
	CountryCode string  `json:"country_code,omitempty"`
	City        string  `json:"city,omitempty"`
	CityCode    string  `json:"city_code,omitempty"` // tells two cities of one name apart
	Lat         float64 `json:"lat,omitempty"`
	Lon         float64 `json:"lon,omitempty"`
	Priority    int     `json:"priority,omitempty"`
}
