package admin

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// maxValues is for the lists inside of one entry, such as its tags.
const maxValues = 200

// decode reads an answer. Its errors never show the answer: it may have a new
// key.
func decode[T any](res *response, what string) (out T, err error) {
	if json.Unmarshal(res.body, &out) != nil {
		return out, unclear(what)
	}
	return out, nil
}

// decodeList reads the list under a name, one entry after the other: an entry
// with another shape costs only this entry, and is counted. No list is an
// empty one, but an answer that is no object is an error.
func decodeList[T any](res *response, name string) (out []T, unread int, err error) {
	var all map[string]json.RawMessage
	var entries []json.RawMessage
	if json.Unmarshal(res.body, &all) != nil || all == nil {
		return nil, 0, unclear("the list of " + name)
	}
	if list := bytes.TrimSpace(all[name]); len(list) > 0 && json.Unmarshal(list, &entries) != nil {
		return nil, 0, unclear("the list of " + name)
	}
	for _, entry := range entries {
		var one T
		if bytes.Equal(bytes.TrimSpace(entry), []byte("null")) || json.Unmarshal(entry, &one) != nil {
			unread++
			continue
		}
		out = append(out, one)
	}
	return out, unread, nil
}

// unix reads a time in RFC 3339. Go's zero time, and what is none, is 0.
func unix(s string) int64 {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
	if err != nil || t.Year() <= 1 {
		return 0
	}
	return t.Unix()
}

// exact says that cleanAll changes nothing. Tags and routes must be like that,
// because a change replaces all of them with what we have.
func exact(lists ...[]string) bool {
	for _, all := range lists {
		if len(all) > maxValues || slices.ContainsFunc(all, func(s string) bool { return clean(s) != s }) {
			return false
		}
	}
	return true
}

func cleanAll(all []string) (out []string) {
	for _, s := range all[:min(len(all), maxValues)] {
		out = append(out, clean(s))
	}
	return out
}
