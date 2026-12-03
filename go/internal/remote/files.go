package remote

import (
	"context"
	"encoding/json"
	"net/http"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

var rootKinds = []string{"primary", "removable", "volume"}

// fileNameOK reports whether name can be a single received file inside the
// device's inbox: one path segment, no hidden files, no partial/deletion marker.
func fileNameOK(name string) bool {
	if name == "" || len(name) > 255 || !utf8.ValidString(name) {
		return false
	}
	if name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return false
	}
	if strings.HasSuffix(name, ".partial") || strings.HasSuffix(name, ".deleted") {
		return false
	}
	for _, r := range name {
		if r == '/' || r == '\\' || r == 0 || unicode.IsControl(r) {
			return false
		}
	}
	return path.Base(name) == name && path.Clean(name) == name && !path.IsAbs(name)
}

// storagePathOK reports whether p is a valid clean POSIX path on the device.
func storagePathOK(p string) bool {
	if p == "" || len(p) > 1024 || !utf8.ValidString(p) || !path.IsAbs(p) {
		return false
	}
	for _, r := range p {
		if r == 0 || unicode.IsControl(r) || r == '\\' {
			return false
		}
	}
	if path.Clean(p) != p {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// entryNameOK reports whether name can be one visible directory entry.
func entryNameOK(name string) bool {
	if name == "" || len(name) > 255 || !utf8.ValidString(name) || strings.HasPrefix(name, ".") {
		return false
	}
	for _, r := range name {
		if r == '/' || r == 0 || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// shareNameOK reports whether name matches Android's Taildrive share rule:
// 1..40 ASCII letters, digits or underscore.
func shareNameOK(name string) bool {
	if name == "" || len(name) > 40 {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_')
	})
}

// Files lists received Taildrop files waiting inside the device's app.
func (c *Client) Files(ctx context.Context, node, token string) ([]protocol.RemoteFile, error) {
	if _, err := c.allowed(ctx, node, token, protocol.RemoteOpFiles); err != nil {
		return nil, err
	}
	var got struct {
		Files []struct {
			Name    string `json:"name"`
			Size    int64  `json:"size"`
			ModTime int64  `json:"modTime"`
		} `json:"files"`
	}
	if err := c.get(ctx, node, token, "/v1/files", &got); err != nil {
		return nil, err
	}
	out := make([]protocol.RemoteFile, 0, min(len(got.Files), maxFiles))
	for _, f := range got.Files[:min(len(got.Files), maxFiles)] {
		if !fileNameOK(f.Name) {
			continue
		}
		out = append(out, protocol.RemoteFile{
			Name:    f.Name,
			Size:    max(f.Size, 0),
			ModTime: max(f.ModTime, 0),
		})
	}
	return out, nil
}

// Storage lists storage volumes (when p.Path == "") or one folder on the device.
// Nothing changes on the device, so a lost answer is never marked Unknown.
func (c *Client) Storage(ctx context.Context, token string, p protocol.RemoteStorageParams) (protocol.RemoteStorage, error) {
	if (p.Path != "" && !storagePathOK(p.Path)) || p.Offset < 0 || p.Offset > maxStorageOffset || (p.Path == "" && p.Offset != 0) {
		return protocol.RemoteStorage{}, Refuse(protocol.RemoteBadValue, "")
	}
	if _, err := c.allowed(ctx, p.Node, token, protocol.RemoteOpStorageList); err != nil {
		return protocol.RemoteStorage{}, err
	}
	body, err := json.Marshal(struct {
		Path   string `json:"path"`
		Offset int    `json:"offset"`
	}{p.Path, p.Offset})
	if err != nil {
		return protocol.RemoteStorage{}, err
	}
	a, err := c.do(ctx, p.Node, request{path: "/v1/storage/list", token: token, body: string(body), post: true, changes: false})
	if err != nil {
		return protocol.RemoteStorage{}, err
	}
	if a.status != http.StatusOK {
		return protocol.RemoteStorage{}, refusal(a, false)
	}
	var got struct {
		Path   string `json:"path"`
		Parent string `json:"parent"`
		Roots  []struct {
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Path  string `json:"path"`
			Free  int64  `json:"free"`
			Total int64  `json:"total"`
		} `json:"roots"`
		Entries []struct {
			Name string `json:"name"`
			Dir  bool   `json:"dir"`
			Size int64  `json:"size"`
			Time int64  `json:"time"`
		} `json:"entries"`
		Offset    int  `json:"offset"`
		Truncated bool `json:"truncated"`
		Limited   bool `json:"limited"`
	}
	if json.Unmarshal(a.body, &got) != nil {
		return protocol.RemoteStorage{}, Refuse(protocol.RemoteGarbled, "")
	}
	out := protocol.RemoteStorage{Limited: got.Limited}
	if p.Path == "" {
		for _, r := range got.Roots[:min(len(got.Roots), maxStorageRoots)] {
			if !storagePathOK(r.Path) {
				continue
			}
			kind := one(r.Kind, rootKinds...)
			if kind == "" {
				kind = "volume"
			}
			out.Roots = append(out.Roots, protocol.RemoteStorageRoot{
				Kind:  kind,
				Name:  Clean(r.Name, 64),
				Path:  r.Path,
				Free:  max(r.Free, 0),
				Total: max(r.Total, 0),
			})
		}
		return out, nil
	}
	if !storagePathOK(got.Path) {
		return protocol.RemoteStorage{}, Refuse(protocol.RemoteGarbled, "")
	}
	out.Path = got.Path
	out.Offset = p.Offset
	out.NextOffset = p.Offset + len(got.Entries)
	if got.Parent != "" && storagePathOK(got.Parent) {
		out.Parent = got.Parent
	}
	for _, e := range got.Entries {
		if !entryNameOK(e.Name) {
			continue
		}
		if len(out.Entries) == maxStorageItems {
			out.Truncated = true
			break
		}
		size := max(e.Size, 0)
		if e.Dir {
			size = 0
		}
		out.Entries = append(out.Entries, protocol.RemoteStorageEntry{
			Name: e.Name,
			Dir:  e.Dir,
			Size: size,
			Time: max(e.Time, 0),
		})
	}
	out.Truncated = out.Truncated || got.Truncated
	return out, nil
}
