package supervisor

import "testing"

func TestLogoutCutShort(t *testing.T) {
	for _, tt := range []struct {
		what, state, authURL string
		key, loggedOut, want bool
	}{
		{"the control server did not answer", "Stopped", "", true, true, true},
		{"after a start without the saved map", "NeedsLogin", "", true, true, true},
		{"a new account, never logged in", "NeedsLogin", "", false, true, false},
		{"only disconnected", "Stopped", "", true, false, false},
		{"a login that waits for its network map", "NeedsLogin", "", true, false, false},
		{"a login with its link out", "NeedsLogin", "https://login.example/a", true, true, false},
		{"connected", "Running", "", true, true, false},
		{"not known yet", "NoState", "", true, true, false},
	} {
		if got := logoutCutShort(tt.state, tt.authURL, tt.key, tt.loggedOut); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.what, got, tt.want)
		}
	}
}
