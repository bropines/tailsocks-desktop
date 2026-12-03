package taildrive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Changes of another device's share, and the beginning of a file. Each one is
// one request, and nothing is replaced: what would replace something fails
// with protocol.DriveExists. The device decides whether the share may be
// changed at all, and says so with 403.

// ErrLimit is wrapped by errors about an amount that cannot be asked for.
var ErrLimit = errors.New("this is more than can be asked for")

// ErrLocked is wrapped by errors about a file that the device is still
// writing, perhaps for a request that was ended a moment ago.
var ErrLocked = errors.New("the device is still writing it")

var errExists = &Problem{protocol.DriveExists, "there is already a file or folder with this name"}

// inShare checks a path of something in a share: a device, its share, and at
// least one name.
func inShare(path []string) error {
	if len(path) < 3 {
		return fmt.Errorf("%w: only what is in a share can be changed", ErrPath)
	}
	return CheckPath(path)
}

// change sends a request that must be answered with one of 200, 201 and 204.
// Other codes of codes are problems of their own.
func (c Client) change(ctx context.Context, method string, whole []string, header http.Header,
	body io.Reader, size int64, codes map[int]*Problem) error {
	if header == nil {
		header = http.Header{}
	}
	resp, err := c.send(ctx, method, whole, header, body, size)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10)) // so that a short answer is complete
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		return nil
	}
	if resp.StatusCode == http.StatusLocked {
		return fmt.Errorf("%w (Taildrive answered 423 Locked)", ErrLocked)
	}
	if p, ok := codes[resp.StatusCode]; ok {
		return &Problem{p.Code, fmt.Sprintf("%s (Taildrive answered %d %s)", p.Text, resp.StatusCode, http.StatusText(resp.StatusCode))}
	}
	err = status(resp, 0, true)
	var p *Problem
	if errors.As(err, &p) && p.Code == protocol.DriveDenied {
		return &Problem{p.Code, "the device does not allow changes here: " + p.Text}
	}
	return err
}

var noParent = &Problem{protocol.DriveNotFound, "the folder that it would be in is not there"}

// Mkdir makes a folder. path ends with its name.
func (c Client) Mkdir(ctx context.Context, root, path []string) error {
	if err := inShare(path); err != nil {
		return err
	}
	whole, err := join(root, path)
	if err != nil {
		return err
	}
	return c.change(ctx, "MKCOL", whole, nil, nil, 0, map[int]*Problem{
		http.StatusMethodNotAllowed: errExists, http.StatusConflict: noParent,
	})
}

// Move gives a file or folder another name or place in the same share. It
// never replaces what is at to.
func (c Client) Move(ctx context.Context, root, from, to []string) error {
	if err := inShare(from); err != nil {
		return err
	}
	if err := inShare(to); err != nil {
		return err
	}
	switch {
	case from[0] != to[0] || from[1] != to[1]:
		return fmt.Errorf("%w: it can only be moved within its share", ErrPath)
	case slices.Equal(from, to):
		return errExists
	case len(to) > len(from) && slices.Equal(to[:len(from)], from):
		return fmt.Errorf("%w: a folder cannot be moved into itself", ErrPath)
	}
	whole, err := join(root, from)
	if err != nil {
		return err
	}
	dest, err := join(root, to)
	if err != nil {
		return err
	}
	return c.change(ctx, "MOVE", whole, http.Header{"Destination": {address(dest)}, "Overwrite": {"F"}}, nil, 0,
		map[int]*Problem{http.StatusPreconditionFailed: errExists, http.StatusConflict: noParent})
}

// Delete deletes a file, or a folder with everything in it.
func (c Client) Delete(ctx context.Context, root, path []string) error {
	if err := inShare(path); err != nil {
		return err
	}
	whole, err := join(root, path)
	if err != nil {
		return err
	}
	return c.change(ctx, http.MethodDelete, whole, nil, nil, 0, nil)
}

// Exists reports whether there is a file or folder at path. tailscaled keeps
// answers for some seconds, but forgets them after its own changes.
func (c Client) Exists(ctx context.Context, root, path []string) (bool, error) {
	whole, err := join(root, path)
	if err != nil {
		return false, err
	}
	resp, err := c.do(ctx, "PROPFIND", whole, http.Header{"Depth": {"0"}})
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, maxList))
	err = status(resp, http.StatusMultiStatus, len(path) > 0)
	var p *Problem
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &p) && p.Code == protocol.DriveNotFound:
		return false, nil
	}
	return false, err
}

// Put writes a new file of size bytes from body. It does not look first
// whether there is one: see Exists. If it fails, a part of the file may be
// left on the device.
func (c Client) Put(ctx context.Context, root, path []string, body io.Reader, size int64) error {
	if err := inShare(path); err != nil {
		return err
	}
	if size < 0 {
		return fmt.Errorf("%w: the size of a file must be known", ErrLimit)
	}
	whole, err := join(root, path)
	if err != nil {
		return err
	}
	return c.change(ctx, http.MethodPut, whole, http.Header{"Content-Type": {"application/octet-stream"}}, body, size,
		map[int]*Problem{http.StatusMethodNotAllowed: errExists, http.StatusConflict: noParent})
}

// Read returns at most limit bytes from the beginning of a file, the size of
// the whole file or -1, and whether there is more.
func (c Client) Read(ctx context.Context, root, path []string, limit int64) (data []byte, size int64, more bool, err error) {
	if limit < 0 || limit > protocol.DriveMaxRead {
		return nil, 0, false, fmt.Errorf("%w: at most %d bytes can be read", ErrLimit, protocol.DriveMaxRead)
	}
	if err := inShare(path); err != nil {
		return nil, 0, false, err
	}
	whole, err := join(root, path)
	if err != nil {
		return nil, 0, false, err
	}
	// One byte more shows whether there is more.
	resp, err := c.do(ctx, http.MethodGet, whole, http.Header{"Range": {"bytes=0-" + strconv.FormatInt(limit, 10)}})
	if err != nil {
		return nil, 0, false, err
	}
	defer resp.Body.Close()
	size = -1
	switch resp.StatusCode {
	case http.StatusOK:
		size = max(resp.ContentLength, -1)
	case http.StatusPartialContent:
		size = total(resp.Header.Get("Content-Range"))
	case http.StatusRequestedRangeNotSatisfiable: // an empty file
		if total(resp.Header.Get("Content-Range")) == 0 {
			return []byte{}, 0, false, nil
		}
		fallthrough
	default:
		err = status(resp, http.StatusOK, true)
		if resp.StatusCode == http.StatusMethodNotAllowed {
			err = &Problem{protocol.DriveNotFile, "this is a folder, not a file"}
		}
		return nil, 0, false, err
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, 0, false, err
	}
	if int64(len(data)) > limit {
		data, more = data[:limit], true
	}
	if size >= 0 && size > int64(len(data)) {
		more = true
	}
	return data, size, more, nil
}

// total is the size in a Content-Range, or -1.
func total(header string) int64 {
	_, size, ok := strings.Cut(header, "/")
	if !ok {
		return -1
	}
	n, err := strconv.ParseInt(strings.TrimSpace(size), 10, 64)
	if err != nil || n < 0 {
		return -1
	}
	return n
}
