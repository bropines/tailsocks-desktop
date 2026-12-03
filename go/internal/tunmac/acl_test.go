//go:build !windows

package tunmac

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func TestCheckChain(t *testing.T) {
	const file = "/Library/PrivilegedHelperTools/TailSocks/tailscaled"
	disk := func(changed map[string]Owner) func(string) (Owner, error) {
		return func(path string) (Owner, error) {
			if o, ok := changed[path]; ok {
				return o, nil
			}
			switch path {
			case file:
				return Owner{Mode: 0o755}, nil
			case "/", "/Library", "/Library/PrivilegedHelperTools/TailSocks":
				return Owner{Mode: fs.ModeDir | 0o755}, nil
			case "/Library/PrivilegedHelperTools":
				return Owner{Mode: fs.ModeDir | fs.ModeSticky | 0o755}, nil
			}
			return Owner{}, errors.New("no such file: " + path)
		}
	}
	if err := checkChain(file, disk(nil)); err != nil {
		t.Errorf("control, the folders as macOS has them: %v", err)
	}
	dir := fs.ModeDir | 0o755
	for name, c := range map[string]struct {
		path    string
		changed map[string]Owner
		want    string
	}{
		"a user's file":             {file, map[string]Owner{file: {UID: 501, Mode: 0o755}}, "belongs to user 501"},
		"writable by the group":     {file, map[string]Owner{file: {Mode: 0o775}}, "changed by others"},
		"writable by everyone":      {file, map[string]Owner{file: {Mode: 0o757}}, "changed by others"},
		"not a file":                {file, map[string]Owner{file: {Mode: dir}}, "not a file"},
		"a device":                  {file, map[string]Owner{file: {Mode: fs.ModeDevice | 0o755}}, "not a file"},
		"a link":                    {file, map[string]Owner{file: {Mode: fs.ModeSymlink | 0o777}}, "symbolic link"},
		"a user's folder":           {file, map[string]Owner{"/Library/PrivilegedHelperTools/TailSocks": {UID: 501, Mode: dir}}, "belongs to user 501"},
		"a folder like /tmp":        {file, map[string]Owner{"/Library": {Mode: fs.ModeDir | fs.ModeSticky | 0o777}}, "changed by others"},
		"a folder that is a link":   {file, map[string]Owner{"/Library": {Mode: fs.ModeSymlink | 0o755}}, "symbolic link"},
		"a folder that is a file":   {file, map[string]Owner{"/Library": {Mode: 0o755}}, "not a folder"},
		"the root folder":           {file, map[string]Owner{"/": {Mode: fs.ModeDir | 0o775}}, "changed by others"},
		"a folder that is missing":  {"/opt/x/tailscaled", map[string]Owner{"/opt/x/tailscaled": {Mode: 0o755}}, "no such file"},
		"not a full path":           {"tailscaled", nil, "not a full, plain path"},
		"a path with dots":          {"/Library/../Users/ann/tailscaled", nil, "not a full, plain path"},
		"a path with a double dash": {"/Library//PrivilegedHelperTools/TailSocks/tailscaled", nil, "not a full, plain path"},
		"the root folder itself":    {"/", nil, "not a file"},
	} {
		if err := checkChain(c.path, disk(c.changed)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v; want %q", name, err, c.want)
		}
	}
}
