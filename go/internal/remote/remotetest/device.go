// Package remotetest is a managed device for tests. Its rules are those of
// Android's own device: appctr/remote_server.go and remote_pair.go, at the
// commit c2224f4be8167e51864d451da36895bbd815b58b. It does not ask who calls.
package remotetest

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
)

// Token is what the device gives out, as long as a real one.
const Token = "tok-0123456789abcdefghijklmnopqrstuvwxyzABC"

const attempts = 5

// Reply replaces the device's own answer once. Without a status the
// connection ends without an answer, after the request was read.
type Reply struct {
	Status int
	Body   string
}

// Device is an HTTP handler. Change its fields only with Do.
type Device struct {
	mu sync.Mutex

	Node, Name string
	Class      string // "owner" or "guest"
	Code       string // on its screen now, or ""
	Paired     bool
	First      bool // of the first version
	Full       bool // the device's switch for full control
	Files      bool // the device's switch for network access to files
	// Script has the next answers for a request such as "GET /v1/status".
	Script map[string][]Reply
	// Asked, if there, is called with each request, before its answer.
	Asked func(route string)

	Guard          *Guarded
	Pending        bool   // its app does not answer to guarded changes in time
	Unarmed        bool   // it makes them, but can't take them back
	RelaysErr      string // refusal message for reconnect_relays, when non-empty
	NoElevation    bool   // device refuses guest full rights requests
	Elevated       map[string]any
	Permissions    []map[string]any
	AskedPerm      map[string]any
	Waiting        []map[string]any
	Receive        map[string]any
	Saved          []map[string]any
	Shares         []map[string]any
	Fetch          map[string]any
	Roots          []map[string]any
	StorageEntries map[string][]map[string]any
	StorageLimited bool
	StoragePage    int    // max entries per storage_list answer when > 0
	SaveErr        string // refusal message for save_received, when non-empty

	spent    string
	wrong    int
	requests []string
	values   map[string]string
	guards   int
}

// Do changes the device.
func (d *Device) Do(f func(d *Device)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f(d)
}

// Show shows a new code, which may by chance be the last one again.
func (d *Device) Show(code string) {
	d.Do(func(d *Device) { d.Code, d.spent, d.wrong = code, "", 0 })
}

// Requests returns the requests since the last time, each as its method, path
// and body, but never with its token. Those that a real device would not
// accept begin with "BAD".
func (d *Device) Requests() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	defer func() { d.requests = nil }()
	return d.requests
}

func isAddress(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	_, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func refuse(w http.ResponseWriter, status int, word string) {
	write(w, status, map[string]any{"error": word})
}

// decode takes no field that it does not know.
func decode(body string, into any) bool {
	if body == "" {
		body = "{}"
	}
	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	return dec.Decode(into) == nil && !dec.More()
}

func (d *Device) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
	body, route := string(b), r.Method+" "+r.URL.RequestURI()
	d.mu.Lock()
	defer d.mu.Unlock()
	said := strings.TrimSpace(route + " " + body)
	if r.Header.Get("Origin") != "" || !isAddress(r.Host) || r.Header.Get("X-Tailsocks-Remote") != "2" ||
		body != "" && r.Header.Get("Content-Type") != "application/json" || strings.Contains(route+body, Token) {
		said = "BAD " + said
	}
	open := slices.Contains([]string{"GET /v1/hello", "POST /v1/pair"}, route)
	if open && r.Header.Get("Authorization") != "" {
		said = "BAD " + said // the token goes only where it is needed
	}
	d.requests = append(d.requests, said)
	if d.Asked != nil {
		d.Asked(route)
	}
	if next := d.Script[route]; len(next) > 0 {
		d.Script[route] = next[1:]
		if next[0].Status == 0 {
			panic(http.ErrAbortHandler)
		}
		w.WriteHeader(next[0].Status)
		io.WriteString(w, next[0].Body)
		return
	}
	if !open && (!d.Paired || r.Header.Get("Authorization") != "Bearer "+Token) {
		refuse(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	switch route {
	case "GET /v1/hello":
		write(w, http.StatusOK, map[string]any{
			"app": "tailsocks", "api": 1, "deviceClass": "tv", "name": d.Name, "nodeId": d.Node, "pairing": d.Code != "",
		})
	case "POST /v1/pair":
		d.pair(w, body)
	case "POST /v1/unpair":
		d.Paired = false
		write(w, http.StatusOK, struct{}{})
	default:
		if !d.read(w, route) && !d.changes(w, route, body) {
			refuse(w, http.StatusNotFound, "not_found")
		}
	}
}

func (d *Device) pair(w http.ResponseWriter, body string) {
	var in struct {
		Code string `json:"code"`
	}
	switch {
	case !decode(body, &in) || len(in.Code) != 6:
		refuse(w, http.StatusBadRequest, "bad_request")
	case d.spent != "" && in.Code == d.spent:
		refuse(w, http.StatusConflict, "used")
	case d.Code == "":
		refuse(w, http.StatusForbidden, "closed")
	case in.Code != d.Code:
		d.wrong++
		left, word := attempts-d.wrong, "wrong"
		if left == 0 {
			d.Code, d.wrong, word = "", 0, "locked"
		}
		write(w, http.StatusForbidden, map[string]any{"error": word, "attemptsLeft": left})
	default:
		d.spent, d.Code, d.wrong, d.Paired = d.Code, "", 0, true
		left := -1
		if d.Class == "guest" {
			left = 86400
		}
		write(w, http.StatusOK, map[string]any{
			"token": Token, "class": d.Class, "left": left, "expires": 0, "nodeId": d.Node, "name": d.Name,
		})
	}
}
