package vmonly

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRefusal(t *testing.T) {
	dir := t.TempDir()
	vm, other, none := filepath.Join(dir, "vm"), filepath.Join(dir, "other"), filepath.Join(dir, "none")
	for path, text := range map[string]string{vm: word + "\r\n", other: word + "-2"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if r := refusal(vm, true, true); r != "" {
		t.Errorf("in the VM: %s", r)
	}
	for _, c := range []struct {
		file            string
		asked, elevated bool
		want            string
	}{
		{vm, false, true, "-" + Flag},
		{vm, true, false, "administrator"},
		{other, true, true, "not the disposable test VM"},
		{none, true, true, "not the disposable test VM"},
	} {
		if r := refusal(c.file, c.asked, c.elevated); !strings.Contains(r, c.want) {
			t.Errorf("%+v: %q", c, r)
		}
	}
	// On a computer that is no test VM, such as the one that builds this.
	if r := Refusal(true, true); r == "" {
		if _, err := os.Stat(marker); err != nil {
			t.Error("allowed without the marker file")
		}
	}
}

func TestMacRefusal(t *testing.T) {
	dir := t.TempDir()
	vm, other, none := filepath.Join(dir, "vm"), filepath.Join(dir, "other"), filepath.Join(dir, "none")
	s3, noS3 := filepath.Join(dir, "s3"), filepath.Join(dir, "no-s3")
	for path, text := range map[string]string{vm: word + "\n", other: "yes"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(s3, 0o700); err != nil {
		t.Fatal(err)
	}
	if r := macRefusal(vm, noS3, true, true); r != "" {
		t.Errorf("in the VM: %s", r)
	}
	for _, c := range []struct {
		file, s3    string
		asked, root bool
		want        string
	}{
		{vm, noS3, false, true, "-" + Flag},
		{vm, noS3, true, false, "root"},
		{other, noS3, true, true, "not a disposable test VM"},
		{none, noS3, true, true, "not a disposable test VM"},
		{vm, s3, true, true, "exit node spike"},
	} {
		if r := macRefusal(c.file, c.s3, c.asked, c.root); !strings.Contains(r, c.want) {
			t.Errorf("%+v: %q", c, r)
		}
	}
	// On a computer that is no test VM, such as the one that builds this.
	if r := MacRefusal(true, true); r == "" {
		if _, err := os.Stat(macMarker); err != nil {
			t.Error("allowed without the marker file")
		}
	}
}
