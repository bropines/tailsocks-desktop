package supervisor

import (
	"os"
	"path/filepath"
	"testing"

	win "golang.org/x/sys/windows"
)

func checkPrivate(t *testing.T, path string) {
	t.Helper()
	user, err := win.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	wanted, err := win.SecurityDescriptorFromString("D:P(A;;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := sameAccess(win.Handle(f.Fd()), wanted); err != nil {
		t.Errorf("%s: %v", path, err)
	}
}

// CONTROL: a usual file gets its access list from the folder.
func TestSameAccessSeesOtherUsers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usual")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	user, err := win.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	wanted, err := win.SecurityDescriptorFromString("D:P(A;;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}
	if err := sameAccess(win.Handle(f.Fd()), wanted); err == nil {
		t.Error("others can read it, but it was taken for private")
	}
}
