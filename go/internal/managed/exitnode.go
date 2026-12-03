package managed

import (
	"net/http"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/remote"
)

// maxExitNodes is remoteMaxExitNodes in appctr/remote_server.go. The managing
// side reads no more either.
const maxExitNodes = 2000

// exitNodes lists those that can be used, as tailscaled says it now.
func (m *Manager) exitNodes(rq *request) (int, any) {
	nodes, err := m.host.ExitNodes(rq.ctx)
	if err != nil {
		return http.StatusServiceUnavailable, refusal{"unavailable", "tailscaled does not answer"}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.current(rq) {
		return http.StatusServiceUnavailable, refusal{Error: "unavailable"}
	}
	out := struct {
		Nodes []ExitNode `json:"nodes"`
	}{[]ExitNode{}}
	out.Nodes = append(out.Nodes, nodes[:min(len(nodes), maxExitNodes)]...)
	return http.StatusOK, out
}

// setExitNode chooses one that is in the list and online, the same as for the
// user. An empty ID is none, and needs another right. It is always undone
// unless it is confirmed, also if the device does not ask for that.
func (m *Manager) setExitNode(rq *request) (int, any) {
	var in struct {
		ID    string `json:"id"`
		Guard bool   `json:"guard"`
	}
	if !decode(rq.body, &in) || in.ID != "" && !remote.IsNodeID(in.ID) {
		return http.StatusBadRequest, refusal{Error: "bad_request"}
	}
	return m.makeChange(rq, func() (wanted, int, any) {
		w := wanted{key: KeyExitNode, right: rightClearExit, op: protocol.ManagedExitNode}
		if in.ID == "" {
			return w, 0, nil
		}
		nodes, err := m.host.ExitNodes(rq.ctx)
		if err != nil {
			status, refused := unchanged(http.StatusServiceUnavailable, "unavailable", "tailscaled does not answer")
			return w, status, refused
		}
		at := slices.IndexFunc(nodes, func(n ExitNode) bool { return n.ID == in.ID })
		switch {
		case at < 0:
			return w, http.StatusNotFound, refusal{"not_found", "not one of this device's exit nodes"}
		case !nodes[at].Online:
			return w, http.StatusConflict, refusal{"refused", "this exit node is offline now, so nothing was changed"}
		}
		w.right, w.to, w.detail = rightChooseExit, Value{Node: in.ID}, nodes[at].Name
		if w.detail == "" {
			w.detail = in.ID
		}
		return w, 0, nil
	})
}
