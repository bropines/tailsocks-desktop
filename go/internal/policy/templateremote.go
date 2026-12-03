package policy

// Templates that are downloaded, as in Android's TemplateSource.kt (a9dae8cc):
// an index with the sha256 of each file, the files beside it, limits on their
// size, and a version that must be higher than the built-in one. What comes is
// data like the built-in files: it goes through parseTemplate, and nothing in it
// is run. Whoever calls this decides when, and by which way it connects.
//
// Unlike Android, a file with "minApp" is skipped: it names a version of that
// app. Android asks again after six hours when its catalog opens. Here only a
// click asks.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// TemplatesIndexURL is where the published set is, as in Android. The files of
// the index are read from beside it.
const TemplatesIndexURL = "https://bropines.github.io/tailsocks/templates/index.json"

const (
	maxIndexBytes   = 64 << 10
	maxFileBytes    = 64 << 10
	maxTotalBytes   = 1 << 20
	maxRemoteSet    = 100
	maxSkippedShown = 20
)

var (
	remoteFile = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}\.json$`)
	remoteSHA  = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

// Get reads one file of at most limit bytes. It is an error if there is more,
// or the answer is not a success.
type Get func(url string, limit int) ([]byte, error)

// RemoteSkip is a file of the set that is not used, and why.
type RemoteSkip struct{ File, Reason string }

// RemoteSet is what was downloaded. Files has the exact bytes of each template
// that checked out, by file name, so that the set can be kept and checked again.
type RemoteSet struct {
	Index     []byte
	Files     map[string][]byte
	Templates []*Template
	Skipped   []RemoteSkip
}

type remoteIndex struct {
	Schema    int `json:"schema"`
	Templates []struct {
		ID      string `json:"id"`
		File    string `json:"file"`
		Version int    `json:"version"`
		SHA256  string `json:"sha256"`
	} `json:"templates"`
}

// ReadRemoteSet checks an index and its files. A bad index is an error; a bad
// file is only skipped, with its reason. A file whose version the built-in set
// already has is left out without a word.
//
//	set, err := policy.ReadRemoteSet(index, base, get, have)
func ReadRemoteSet(index []byte, base string, get Get, have []*Template) (*RemoteSet, error) {
	var idx remoteIndex
	if len(index) > maxIndexBytes {
		return nil, errors.New("index.json is too big")
	}
	if err := json.Unmarshal(index, &idx); err != nil {
		return nil, errors.New("index.json does not parse")
	}
	if idx.Schema < 1 || idx.Schema > templateSchema {
		return nil, fmt.Errorf("index.json is schema %d", idx.Schema)
	}
	built := map[string]int{}
	for _, t := range have {
		if !t.Downloaded {
			built[t.ID] = t.Version
		}
	}
	set := &RemoteSet{Index: index, Files: map[string][]byte{}}
	skip := func(file, format string, args ...any) {
		if len(set.Skipped) < maxSkippedShown {
			set.Skipped = append(set.Skipped, RemoteSkip{clip(file, 80), clip(fmt.Sprintf(format, args...), 200)})
		}
	}
	total := len(index)
	for _, e := range idx.Templates[:min(len(idx.Templates), maxRemoteSet)] {
		switch {
		case !remoteFile.MatchString(e.File):
			skip(e.File, "this is no file name that is used")
			continue
		case !remoteSHA.MatchString(e.SHA256):
			skip(e.File, "the sha256 is not one")
			continue
		case !templateID.MatchString(e.ID) || len(e.ID) > 64:
			skip(e.File, "the id is not valid")
			continue
		case e.Version < 1:
			skip(e.File, "the version is %d", e.Version)
			continue
		case built[e.ID] >= e.Version:
			continue
		}
		raw, err := get(base+e.File, maxFileBytes)
		if err != nil {
			skip(e.File, "%v", err)
			continue
		}
		if total += len(raw); total > maxTotalBytes {
			skip(e.File, "the set is over %d bytes, so this and the rest are not used", maxTotalBytes)
			break
		}
		t, err := checkRemote(e.ID, e.Version, e.SHA256, raw)
		if err != nil {
			skip(e.File, "%v", err)
			continue
		}
		t.Downloaded = true
		set.Files[e.File] = raw
		set.Templates = append(set.Templates, t)
	}
	return set, nil
}

func checkRemote(id string, version int, want string, raw []byte) (*Template, error) {
	if len(raw) > maxFileBytes {
		return nil, errors.New("the file is too big")
	}
	if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != strings.ToLower(want) {
		return nil, errors.New("its sha256 is not the one the index lists")
	}
	t, err := parseTemplate(raw)
	if err != nil {
		return nil, err
	}
	if t.ID != id || t.Version != version {
		return nil, fmt.Errorf("it is %s %d, and the index says %s %d", t.ID, t.Version, id, version)
	}
	return t, nil
}

// MergeTemplates puts a downloaded template in the place of a built-in one of
// the same id when its version is higher, and the others after them.
func MergeTemplates(builtin []*Template, remote []*Template) []*Template {
	out := append([]*Template(nil), builtin...)
	for _, r := range remote {
		found := false
		for i, b := range out {
			if b.ID != r.ID {
				continue
			}
			found = true
			if r.Version > b.Version {
				out[i] = r
			}
		}
		if !found {
			out = append(out, r)
		}
	}
	return out
}
