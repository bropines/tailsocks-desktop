package protocol

// Layer says which tailsocksd it is. "tailsocksd --print-build" prints it too.
type Layer struct {
	Version string `json:"version"`
	// Build is when its package was made, as 14 digits in UTC, such as
	// 20261201021800. The app of the same package has the same one. It only
	// orders builds with the same version. "" is not known, and not old.
	Build string `json:"build,omitempty"`
}
