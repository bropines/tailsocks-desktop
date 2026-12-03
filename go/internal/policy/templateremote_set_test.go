package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// published is a built-in file with another version (and id, if given).
func published(t *testing.T, id string, version int, newID string) []byte {
	t.Helper()
	raw, err := templateFiles.ReadFile("templates/" + id + ".json")
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(raw), `"version": 1`, fmt.Sprintf(`"version": %d`, version), 1)
	if newID != "" {
		s = strings.Replace(s, `"id": "`+id+`"`, `"id": "`+newID+`"`, 1)
	}
	return []byte(s)
}

// indexOf lists entries (id, file, sha256) all with version 2.
func indexOf(entries ...[3]string) []byte {
	var b strings.Builder
	b.WriteString(`{"schema":1,"templates":[`)
	for i, e := range entries {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"id":%q,"file":%q,"version":2,"sha256":%q}`, e[0], e[1], e[2])
	}
	b.WriteString(`]}`)
	return []byte(b.String())
}

func sum(raw []byte) string { s := sha256.Sum256(raw); return hex.EncodeToString(s[:]) }

func fromMap(files map[string][]byte) Get {
	return func(url string, limit int) ([]byte, error) {
		raw, ok := files[url]
		if !ok {
			return nil, errors.New("HTTP 404")
		}
		return raw, nil
	}
}

func TestRemoteSetKeepsOnlyWhatChecksOut(t *testing.T) {
	builtin, err := Templates()
	if err != nil {
		t.Fatal(err)
	}
	newer := published(t, "own-devices", 2, "")
	extra := published(t, "own-devices", 1, "own-devices-two") // version 1, the index says 2
	same := published(t, "lock-down", 1, "")
	bad := []byte(`{"not": "a template"}`)
	minApp := append([]byte(`{"minApp": "9.0",`), newer[1:]...)
	files := map[string][]byte{
		"https://x.example/own-devices.json":       newer,
		"https://x.example/extra.json":             extra,
		"https://x.example/lock-down.json":         same,
		"https://x.example/bad.json":               bad,
		"https://x.example/wrong-sha.json":         newer,
		"https://x.example/needs-android-app.json": minApp,
	}
	index := indexOf(
		[3]string{"own-devices", "own-devices.json", sum(newer)},
		[3]string{"own-devices-two", "extra.json", sum(extra)},
		[3]string{"lock-down", "lock-down.json", sum(same)},
		[3]string{"bad", "bad.json", sum(bad)},
		[3]string{"own-devices", "wrong-sha.json", strings.Repeat("0", 64)},
		[3]string{"own-devices", "needs-android-app.json", sum(minApp)},
		[3]string{"x", "../escape.json", sum(bad)},
	)
	set, err := ReadRemoteSet(index, "https://x.example/", fromMap(files), builtin)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tp := range set.Templates {
		got = append(got, fmt.Sprintf("%s %d %v", tp.ID, tp.Version, tp.Downloaded))
	}
	if strings.Join(got, ",") != "own-devices 2 true" {
		t.Fatalf("used %v, skipped %+v", got, set.Skipped)
	}
	if len(set.Skipped) != 6 {
		t.Errorf("skipped %d, want 6: %+v", len(set.Skipped), set.Skipped)
	}
	for _, s := range set.Skipped {
		if s.Reason == "" {
			t.Errorf("%s is skipped without a reason", s.File)
		}
	}
	merged := MergeTemplates(builtin, set.Templates)
	if len(merged) != len(builtin) {
		t.Errorf("%d templates, want %d", len(merged), len(builtin))
	}
	for _, tp := range merged {
		if tp.ID == "own-devices" && (tp.Version != 2 || !tp.Downloaded) {
			t.Error("the newer own-devices is not used")
		}
	}
	for _, tp := range builtin {
		if tp.Downloaded {
			t.Error("MergeTemplates changed a built-in template")
		}
	}
}

func TestRemoteSetNeverTakesOlderOrEqualVersions(t *testing.T) {
	builtin, _ := Templates()
	old := published(t, "own-devices", 1, "")
	called := false
	get := func(string, int) ([]byte, error) { called = true; return old, nil }
	index := []byte(fmt.Sprintf(`{"schema":1,"templates":[{"id":"own-devices","file":"own-devices.json","version":1,"sha256":%q}]}`, sum(old)))
	set, err := ReadRemoteSet(index, "https://x.example/", get, builtin)
	if err != nil || len(set.Templates) != 0 || called {
		t.Errorf("%v %v %v", err, set, called)
	}
}

func TestRemoteSetBadIndexIsAnError(t *testing.T) {
	builtin, _ := Templates()
	for name, index := range map[string]string{
		"not JSON":     `<html>`,
		"other schema": `{"schema":99,"templates":[]}`,
		"no schema":    `{"templates":[]}`,
	} {
		if _, err := ReadRemoteSet([]byte(index), "https://x.example/", fromMap(nil), builtin); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestRemoteSetFileOverTheLimitIsSkipped(t *testing.T) {
	builtin, _ := Templates()
	big := append(published(t, "own-devices", 2, ""), []byte(strings.Repeat(" ", maxFileBytes))...)
	index := indexOf([3]string{"own-devices", "own-devices.json", sum(big)})
	set, err := ReadRemoteSet(index, "https://x.example/", func(string, int) ([]byte, error) { return big, nil }, builtin)
	if err != nil || len(set.Templates) != 0 || len(set.Skipped) != 1 {
		t.Errorf("%v %+v", err, set)
	}
}
