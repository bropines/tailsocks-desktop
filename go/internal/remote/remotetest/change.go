package remotetest

import (
	"fmt"
	"net/http"
	"path"
	"slices"
)

// Guarded is a change that the device takes back unless it is confirmed, as in
// appctr/remote_guard.go. Time only passes with Settle and Revert.
type Guarded struct {
	ID, Key, Old string
	After        int64 // seconds until it can be confirmed
}

// rule is an entry of remoteSettings in appctr/remote_policy.go.
type rule struct {
	key, kind, only, full, guard string
	files                        bool
}

var rules = []rule{
	{key: "accept_dns", kind: "bool", guard: "optional"},
	{key: "accept_routes", kind: "bool", guard: "optional"},
	{key: "exit_node_lan_access", kind: "bool", guard: "optional"},
	{key: "tun_mode", kind: "bool", guard: "always"},
	{key: "auto_reconnect", kind: "bool", only: "true"},
	{key: "auto_start", kind: "bool", only: "true"},
	{key: "keep_awake", kind: "bool", only: "true"},
	{key: "taildrive_enabled", kind: "bool", full: "true", files: true},
	{key: "taildrive_proxy_enabled", kind: "bool", full: "true", files: true},
	{key: "advertise_exit_node", kind: "bool", full: "true"},
	{key: "advertise_routes", kind: "cidrs", full: "*"},
	{key: "full_control", kind: "bool", only: "false"},
}

const exitNodeKey = "exit_node"

// Exits are the exit nodes that the device offers.
var Exits = []string{"nEXIT1", "nEXIT2"}

// Value returns a setting, or the exit node as "exit_node".
func (d *Device) Value(key string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.value(key)
}

func (d *Device) value(key string) string {
	v := d.values[key]
	if at := slices.IndexFunc(rules, func(r rule) bool { return r.key == key }); v == "" && at >= 0 && rules[at].kind == "bool" {
		return "false"
	}
	return v
}

// Set changes a value at the device itself.
func (d *Device) Set(key, value string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.set(key, value)
}

func (d *Device) set(key, value string) {
	if d.values == nil {
		d.values = map[string]string{}
	}
	d.values[key] = value
}

// Settle lets the time pass after which a change can be confirmed.
func (d *Device) Settle() {
	d.Do(func(d *Device) {
		if d.Guard != nil {
			d.Guard.After = 0
		}
	})
}

// Revert lets the time pass after which the device takes a change back.
func (d *Device) Revert() {
	d.Do(func(d *Device) {
		if d.Guard != nil {
			d.set(d.Guard.Key, d.Guard.Old)
			d.Guard = nil
		}
	})
}

// settings is what GET /v1/settings shows.
func (d *Device) settings() []map[string]any {
	owner, out := d.Class == "owner", []map[string]any{}
	for n, r := range rules {
		if d.First && n > 2 {
			break
		}
		row := map[string]any{"key": r.key, "kind": r.kind, "writable": owner, "value": d.value(r.key)}
		if !d.First {
			switch {
			case r.files && !d.Files:
				row["writable"], row["needs"] = false, "files"
			case r.full != "" && !d.Full:
				row["needs"] = "full"
				if r.full == "true" {
					row["only"] = "false"
				}
			case r.only != "":
				row["only"] = r.only
			}
			if r.guard != "" {
				row["guard"] = r.guard
			}
		}
		out = append(out, row)
	}
	return append(out, map[string]any{"key": "app_version", "kind": "text", "writable": false, "value": "6.6.4"})
}

func (d *Device) change(w http.ResponseWriter, key, value string, guarded bool) {
	old := d.value(key)
	if guarded {
		if d.Guard != nil && d.Guard.Key != key {
			refuse(w, http.StatusConflict, "guard_pending")
			return
		}
		if d.Guard != nil {
			old = d.Guard.Old
		}
	}
	d.set(key, value)
	if !guarded || d.Unarmed {
		write(w, http.StatusOK, struct{}{})
		return
	}
	if old == value {
		d.Guard = nil
		write(w, http.StatusOK, struct{}{})
		return
	}
	d.guards++
	d.Guard = &Guarded{ID: fmt.Sprint("g", d.guards), Key: key, Old: old, After: 5}
	guard := map[string]any{"id": d.Guard.ID, "key": key, "seconds": 60, "after": 5}
	if d.Pending {
		write(w, http.StatusGatewayTimeout, map[string]any{"error": "pending", "guard": guard})
		return
	}
	write(w, http.StatusOK, map[string]any{"guard": guard})
}

// changes answers everything else, and says if it knows the route.
func (d *Device) changes(w http.ResponseWriter, route, body string) bool {
	var in struct {
		ID         string `json:"id"`
		Key        string `json:"key"`
		Value      string `json:"value"`
		Action     string `json:"action"`
		Guard      bool   `json:"guard"`
		Permission string `json:"permission"`
		Seconds    *int64 `json:"seconds"`
		Name       string `json:"name"`
		Path       string `json:"path"`
		Offset     *int   `json:"offset"`
	}
	ok := decode(body, &in) && !(d.First && in.Guard)
	switch {
	case !ok:
		refuse(w, http.StatusBadRequest, "bad_request")
	case route == "GET /v1/exit-nodes":
		nodes := []map[string]any{}
		for n, id := range Exits {
			nodes = append(nodes, map[string]any{
				"id": id, "name": "exit-" + id, "online": n == 0, "selected": d.value(exitNodeKey) == id, "suggested": n == 0,
			})
		}
		write(w, http.StatusOK, map[string]any{"nodes": nodes})
	case route == "GET /v1/settings":
		write(w, http.StatusOK, map[string]any{"settings": d.settings()})
	case route == "POST /v1/exit-node":
		if in.ID != "" && !slices.Contains(Exits, in.ID) {
			refuse(w, http.StatusNotFound, "not_found")
		} else if d.may(w, "exit_node.set") {
			d.change(w, exitNodeKey, in.ID, in.Guard)
		}
	case route == "POST /v1/settings":
		if d.may(w, "settings.set") {
			at := slices.IndexFunc(rules, func(r rule) bool { return r.key == in.Key })
			d.setSetting(w, at, in.Value, in.Guard)
		}
	case route == "POST /v1/actions":
		if d.may(w, "action") {
			switch {
			case in.Action == "reconnect":
				write(w, http.StatusOK, struct{}{})
			case in.Action == "reconnect_relays" && !d.First:
				if d.RelaysErr != "" {
					write(w, http.StatusConflict, map[string]any{"error": "refused", "message": d.RelaysErr})
				} else {
					write(w, http.StatusOK, struct{}{})
				}
			case in.Action == "save_received" && !d.First:
				if d.SaveErr != "" {
					write(w, http.StatusConflict, map[string]any{"error": "refused", "message": d.SaveErr})
				} else {
					for _, f := range d.Waiting {
						d.Saved = append(d.Saved, map[string]any{"name": f["name"], "size": f["size"], "time": f["modTime"], "folder": "Download/Taildrop"})
					}
					d.Waiting = nil
					write(w, http.StatusOK, struct{}{})
				}
			case in.Action == "receive_folder_default" && !d.First:
				if reset, _ := d.Receive["reset"].(bool); !reset {
					write(w, http.StatusConflict, map[string]any{"error": "refused", "message": "already using the default folder"})
				} else {
					d.Receive["state"] = "ready"
					d.Receive["folder"] = "Download/Taildrop"
					d.Receive["reset"] = false
					write(w, http.StatusOK, struct{}{})
				}
			default:
				refuse(w, http.StatusForbidden, "forbidden")
			}
		}
	case route == "POST /v1/identify":
		write(w, http.StatusOK, map[string]any{"result": "unseen"})
	case route == "POST /v1/permissions/request":
		if d.First {
			refuse(w, http.StatusNotFound, "not_found")
		} else if d.may(w, "permission.request") {
			if !slices.Contains([]string{"storage", "notifications", "battery", "alarms", "install", "autostart"}, in.Permission) {
				refuse(w, http.StatusForbidden, "forbidden")
			} else {
				write(w, http.StatusOK, map[string]any{"permission": in.Permission, "result": "shown"})
			}
		}
	case route == "POST /v1/elevate/request":
		switch {
		case d.First:
			refuse(w, http.StatusNotFound, "not_found")
		case in.Seconds == nil || !slices.Contains([]int64{900, 3600, 28800, 0}, *in.Seconds):
			refuse(w, http.StatusBadRequest, "bad_request")
		case d.Class != "guest":
			write(w, http.StatusConflict, map[string]any{"error": "refused", "message": "an owner's device has full rights already"})
		case d.Elevated != nil:
			write(w, http.StatusConflict, map[string]any{"error": "refused", "message": "full rights are given already"})
		case d.NoElevation:
			refuse(w, http.StatusForbidden, "forbidden")
		default:
			write(w, http.StatusOK, map[string]any{"result": "notified"})
		}
	case route == "POST /v1/confirm":
		switch {
		case d.Guard == nil || d.Guard.ID != in.ID:
			refuse(w, http.StatusNotFound, "not_found")
		case d.Guard.After > 0:
			write(w, http.StatusConflict, map[string]any{"error": "too_early", "after": d.Guard.After})
		default:
			d.Guard = nil
			write(w, http.StatusOK, struct{}{})
		}
	case route == "POST /v1/files/delete":
		if d.may(w, "files.delete") {
			at := slices.IndexFunc(d.Waiting, func(f map[string]any) bool { return f["name"] == in.Name })
			if at < 0 {
				refuse(w, http.StatusNotFound, "not_found")
			} else {
				d.Waiting = slices.Delete(d.Waiting, at, at+1)
				write(w, http.StatusOK, struct{}{})
			}
		}
	case route == "POST /v1/storage/list":
		if d.First {
			refuse(w, http.StatusNotFound, "not_found")
		} else if d.may(w, "storage.list") {
			offset := 0
			if in.Offset != nil {
				offset = *in.Offset
			}
			if in.Path == "" {
				roots := d.Roots
				if roots == nil {
					roots = []map[string]any{}
				}
				write(w, http.StatusOK, map[string]any{"path": "", "roots": roots, "entries": []any{}, "offset": 0, "truncated": false, "limited": d.StorageLimited})
			} else if entries, exists := d.StorageEntries[in.Path]; !exists {
				refuse(w, http.StatusNotFound, "not_found")
			} else {
				slice := entries[min(offset, len(entries)):]
				truncated := false
				if d.StoragePage > 0 && len(slice) > d.StoragePage {
					slice = slice[:d.StoragePage]
					truncated = true
				}
				parent := path.Dir(in.Path)
				if parent == "/" || parent == "." {
					parent = ""
				}
				write(w, http.StatusOK, map[string]any{
					"path": in.Path, "parent": parent, "entries": slice, "offset": offset, "truncated": truncated, "limited": d.StorageLimited,
				})
			}
		}
	case route == "POST /v1/storage/send":
		if d.First {
			refuse(w, http.StatusNotFound, "not_found")
		} else if d.may(w, "storage.send") {
			dir, name := path.Dir(in.Path), path.Base(in.Path)
			entries := d.StorageEntries[dir]
			at := slices.IndexFunc(entries, func(e map[string]any) bool { return e["name"] == name })
			if at < 0 {
				refuse(w, http.StatusNotFound, "not_found")
			} else if dirFlag, _ := entries[at]["dir"].(bool); dirFlag {
				write(w, http.StatusConflict, map[string]any{"error": "refused", "message": "not a file that can be sent"})
			} else {
				d.Fetch = map[string]any{"id": "f1", "name": name, "size": entries[at]["size"], "state": "sending", "age": 0}
				write(w, http.StatusOK, map[string]any{"id": "f1", "name": name, "size": entries[at]["size"]})
			}
		}
	case route == "POST /v1/shares/add":
		if d.First {
			refuse(w, http.StatusNotFound, "not_found")
		} else if d.may(w, "shares.add") {
			if _, exists := d.StorageEntries[in.Path]; !exists {
				refuse(w, http.StatusNotFound, "not_found")
			} else {
				d.Shares = append(d.Shares, map[string]any{"name": in.Name, "path": in.Path})
				write(w, http.StatusOK, struct{}{})
			}
		}
	case route == "POST /v1/shares/remove":
		if d.First {
			refuse(w, http.StatusNotFound, "not_found")
		} else if d.may(w, "shares.remove") {
			at := slices.IndexFunc(d.Shares, func(s map[string]any) bool { return s["name"] == in.Name })
			if at < 0 {
				refuse(w, http.StatusNotFound, "not_found")
			} else {
				d.Shares = slices.Delete(d.Shares, at, at+1)
				write(w, http.StatusOK, struct{}{})
			}
		}
	default:
		return false
	}
	return true
}

// setSetting refuses like remoteSettingRefusal.
func (d *Device) setSetting(w http.ResponseWriter, at int, value string, guard bool) {
	if at < 0 {
		refuse(w, http.StatusForbidden, "forbidden")
		return
	}
	switch r := rules[at]; {
	case r.files && !d.Files:
		refuse(w, http.StatusForbidden, "files_closed")
	case r.only != "" && value != r.only:
		refuse(w, http.StatusForbidden, "forbidden")
	case !d.Full && (r.full == "true" && value == "true" || r.full == "*" && value != ""):
		refuse(w, http.StatusForbidden, "needs_full")
	default:
		d.change(w, r.key, value, r.guard == "always" || r.guard == "optional" && guard)
	}
}
