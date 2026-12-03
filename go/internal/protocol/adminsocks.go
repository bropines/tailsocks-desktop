package protocol

// AdminViaSocks is a Via that is no account: the profile's own SOCKS5 proxy,
// see AdminProfileParams.SocksAddress. All requests go through it, also those
// to a server on this computer, and no request ever goes around it. It does
// not use the proxy variables. The kill switch of an account does not cover
// it, so AdminAsk asks about that as for a direct connection.
const AdminViaSocks = "socks5"

// MethodAdminSocksPassword sets the password of a profile's SOCKS5 proxy.
// While there is a name without a password, no request is sent. Another
// address or name, or another Via, removes the password.
const MethodAdminSocksPassword = "admin.socks_password" // AdminSocksPasswordParams -> AdminProfiles

// AdminSocksPasswordParams. With an empty password there is none any more. The
// address and the name must be those of the profile now, as it was shown. With
// others, the password is not kept, and the error is CodeAdminChanged.
type AdminSocksPasswordParams struct {
	Profile  string `json:"profile"`
	Address  string `json:"address"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"` // never in a file or a log, and never sent back
}
