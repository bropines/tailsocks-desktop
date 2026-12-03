package tunwin

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// Nothing may be made in a folder that others can change, and what is used is
// checked after it was made.
func TestPrepareDir(t *testing.T) {
	const upper = `C:\ProgramData\TailSocks`
	writable := adminsOnly
	writable.ACEs = append(slices.Clone(admins), allow(sidUsers, rightAddFolder))
	renamable := programData
	renamable.ACEs = append(slices.Clone(programData.ACEs), allow(sidBen, rightDeleteChild))
	for _, c := range []struct {
		name    string
		there   map[string]Security
		race    map[string]Security // somebody makes these right before create
		failing string              // it cannot be made
		made    []string            // without those that were there
		want    string              // a part of the error, or empty
	}{
		{"nothing is there", nil, nil, "", []string{upper, stateDir}, ""},
		{"all is there", map[string]Security{upper: adminsOnly, stateDir: adminsOnly}, nil, "", nil, ""},
		{"only the upper one is there", map[string]Security{upper: adminsOnly}, nil, "", []string{stateDir}, ""},
		{"a user made the upper one", map[string]Security{upper: userMade}, nil, "", nil, upper + ": its owner is " + sidAnn},
		{"a user made both", map[string]Security{upper: userMade, stateDir: userMade}, nil, "", nil, upper + ": its owner is " + sidAnn},
		{"users can add to the upper one", map[string]Security{upper: writable}, nil, "", nil, upper + ": " + sidUsers},
		{"a user owns only the lower one", map[string]Security{upper: adminsOnly, stateDir: userMade}, nil, "", nil, stateDir + ": its owner is " + sidAnn},
		{"a user makes the upper one at the last moment", nil, map[string]Security{upper: userMade}, "", nil, upper + ": its owner is " + sidAnn},
		{"a user makes the lower one at the last moment", nil, map[string]Security{stateDir: userMade}, "", []string{upper}, stateDir + ": its owner is " + sidAnn},
		{"users can replace what is in ProgramData", map[string]Security{`C:\ProgramData`: renamable}, nil, "", []string{upper}, `C:\ProgramData: ` + sidBen},
		{"the upper one cannot be made", nil, nil, upper, nil, upper + ": no space"},
	} {
		files := map[string]Security{`C:\`: driveC, `C:\ProgramData`: programData}
		for path, s := range c.there {
			files[path] = s
		}
		read := func(path string) (Security, error) {
			s, ok := files[path]
			if !ok {
				return s, errors.New("it is not there")
			}
			return s, nil
		}
		var made []string
		err := prepareDir(stateDir, func(path string) error {
			if s, ok := c.race[path]; ok {
				files[path] = s
			}
			if path == c.failing {
				return errors.New("no space")
			}
			if _, ok := files[path]; !ok {
				made, files[path] = append(made, path), adminsOnly
			}
			return nil
		}, read)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
		if !slices.Equal(made, c.made) {
			t.Errorf("%s: made %q, want %q", c.name, made, c.made)
		}
	}
	for _, bad := range []string{`\\server\share\TailSocks\Service`, `C:\ProgramData\..\TailSocks\Service`} {
		err := prepareDir(bad, func(path string) error { t.Errorf("made %s", path); return nil }, disk(nil))
		if err == nil || !strings.Contains(err.Error(), "only administrators can change") {
			t.Errorf("%s: err = %v", bad, err)
		}
	}
}
