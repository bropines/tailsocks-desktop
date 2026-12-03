package remotetest

import (
	"net/http"
	"slices"
)

// Status is the protocol's example, from RemoteContract in Android's
// core/RemoteClientFake.kt, for the node "nKq7Xw2CNTRL".
const Status = `{
  "running": true, "backendState": "Running",
  "version": "1.104.1", "appVersion": "4.11.0", "deviceClass": "tv",
  "name": "living-room-tv", "dnsName": "living-room-tv.tail1234.ts.net", "nodeId": "nKq7Xw2CNTRL",
  "exitNode": {"id": "nFRAexitCNTRL", "name": "exit-frankfurt", "online": true, "selected": true, "country": "Germany", "city": "Frankfurt"},
  "health": [], "since": 1791773780,
  "you": {"class": "owner", "left": -1, "can": ["status", "exit_nodes", "exit_node.set", "settings", "settings.set", "action", "files", "files.delete", "unpair", "permission.request", "folders", "confirm", "identify", "shares.remove"]},
  "caps": ["report", "permissions", "oneway", "suggest", "can", "device", "guard", "identify"],
  "level": "basic",
  "guard": {"id": "g7Jk2", "key": "exit_node", "left": 42, "after": 0},
  "device": {"model": "Xiaomi MiTV-MOOQ1", "android": "11", "sdk": 30, "build": "0e629420", "mode": "proxy", "engine": "", "keyExpiry": 1799539200},
  "advertise": {"exitNode": {"on": true, "approved": false}, "routes": [{"cidr": "192.168.5.0/24", "approved": true}]},
  "fetch": {"id": "t3", "name": "film.mkv", "size": 734003200, "state": "sending", "age": 0}
}`

// What each class may do, as remotePolicy has it, without what is never asked.
var (
	guestOps = []string{"status", "exit_nodes", "exit_node.set", "settings", "files", "unpair", "confirm", "identify", "elevate.request"}
	ownerOps = []string{"status", "exit_nodes", "exit_node.set", "settings", "settings.set", "action", "files", "files.delete", "unpair", "permission.request", "folders", "confirm", "identify", "shares.remove"}
	fullOps  = append(slices.Clone(ownerOps), "shares.add", "storage.list", "storage.send", "diag.report", "diag.log")
	filesOps = []string{"folders", "shares.remove", "shares.add", "storage.list", "storage.send", "diag.report", "diag.log"}

	caps = []string{
		"report", "permissions", "oneway", "suggest", "can", "device", "guard", "mode",
		"identify", "relays", "save", "storage", "shares", "advertise", "diag", "elevate", "files",
	}
)

// can needs mu.
func (d *Device) can() []string {
	all := guestOps
	if d.NoElevation || d.Elevated != nil {
		all = slices.DeleteFunc(slices.Clone(guestOps), func(op string) bool { return op == "elevate.request" })
	}
	if d.Class == "owner" {
		all = ownerOps
		if d.Full {
			all = fullOps
		}
	}
	return slices.DeleteFunc(slices.Clone(all), func(op string) bool { return !d.Files && slices.Contains(filesOps, op) })
}

// may refuses what the caller may not do, like the device's serveHTTP.
func (d *Device) may(w http.ResponseWriter, op string) bool {
	switch {
	case slices.Contains(d.can(), op):
		return true
	case d.Class != "owner":
		refuse(w, http.StatusForbidden, "forbidden")
	case !d.Files && slices.Contains(filesOps, op):
		refuse(w, http.StatusForbidden, "files_closed")
	default:
		refuse(w, http.StatusForbidden, "needs_full")
	}
	return false
}

// status is the first version's, or the newest one.
func (d *Device) status() map[string]any {
	you := map[string]any{"class": d.Class, "left": -1}
	s := map[string]any{
		"running": true, "backendState": "Running", "version": "1.104.1", "appVersion": "6.6.4",
		"deviceClass": "tv", "name": d.Name, "nodeId": d.Node, "health": []string{}, "you": you,
	}
	if id := d.value(exitNodeKey); id != "" {
		s["exitNode"] = map[string]any{"id": id, "name": "exit-" + id, "online": true, "selected": true}
	}
	if d.First {
		return s
	}
	if d.Elevated != nil {
		you["elevated"] = d.Elevated
	}
	if g := d.Guard; g != nil {
		s["guard"] = map[string]any{"id": g.ID, "key": g.Key, "left": 42, "after": g.After}
	}
	you["can"], s["caps"], s["level"] = d.can(), caps, "basic"
	if d.Full {
		s["level"] = "full"
	}
	if d.Class == "owner" {
		s["files"] = map[bool]string{false: "closed", true: "open"}[d.Files]
	}
	if d.Fetch != nil {
		s["fetch"] = d.Fetch
	}
	s["device"] = map[string]any{"model": "Example TV", "android": "14", "mode": "proxy", "keyExpiry": 0}
	if d.Permissions != nil || d.AskedPerm != nil || d.Receive != nil || d.Saved != nil || d.Shares != nil {
		app := map[string]any{}
		if d.Permissions != nil {
			app["permissions"] = d.Permissions
		}
		if d.AskedPerm != nil {
			app["asked"] = d.AskedPerm
		}
		if d.Receive != nil {
			app["receive"] = d.Receive
		}
		if d.Saved != nil {
			app["saved"] = d.Saved
		}
		if d.Shares != nil {
			app["folderCount"] = len(d.Shares)
			if slices.Contains(d.can(), "folders") {
				app["folders"] = d.Shares
			}
		}
		s["app"] = app
	}
	return s
}

// read answers the questions, and says if it was one.
func (d *Device) read(w http.ResponseWriter, route string) bool {
	switch route {
	case "GET /v1/status":
		write(w, http.StatusOK, d.status())
	case "GET /v1/diag/report":
		if d.may(w, "diag.report") {
			write(w, http.StatusOK, map[string]any{"text": "--- TAILSOCKS DIAGNOSTICS ---\nMode: proxy\n"})
		}
	case "GET /v1/diag/log":
		if d.may(w, "diag.log") {
			write(w, http.StatusOK, map[string]any{"lines": []string{"one", "two\u001b[31m"}, "scrubbed": 17})
		}
	case "GET /v1/files":
		if d.may(w, "files") {
			files := d.Waiting
			if files == nil {
				files = []map[string]any{}
			}
			write(w, http.StatusOK, map[string]any{"files": files})
		}
	default:
		return false
	}
	return true
}
