// Package davfs is a file system over a WebDAV server: the layer's proxy for
// other programs. tailsocks-mount shows it as a drive through WinFsp on
// Windows, which has no WebDAV client that sends a password over plain http
// unless the whole computer allows it.
//
// It knows nothing of FUSE, so its tests run on every system. Paths are those
// of FUSE: "/" is the root, parts are separated by "/".
package davfs

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// Errno is what the file system says to the system. Only these are used.
type Errno int

const (
	ENOENT Errno = iota + 1
	EACCES
	EEXIST
	ENOTDIR
	EISDIR
	ENOTEMPTY
	EIO
	EINVAL
	ENOSPC
	EBUSY
)

var errnoNames = map[Errno]string{
	ENOENT: "no such file", EACCES: "access denied", EEXIST: "it exists", ENOTDIR: "not a folder",
	EISDIR: "a folder", ENOTEMPTY: "the folder is not empty", EIO: "input or output failed",
	EINVAL: "not valid", ENOSPC: "no space", EBUSY: "busy",
}

func (e Errno) Error() string { return errnoNames[e] }

// StatusError is an answer of the server that is not a success.
type StatusError struct {
	Method, Path string
	Code         int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s %s: %d %s", e.Method, e.Path, e.Code, http.StatusText(e.Code))
}

// Errno says what the system gets for it.
func (e *StatusError) Errno() Errno {
	switch e.Code {
	case http.StatusNotFound, http.StatusGone, http.StatusConflict: // 409: the parent is missing
		return ENOENT
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusMethodNotAllowed, http.StatusLocked:
		return EACCES
	case http.StatusPreconditionFailed:
		return EEXIST
	case http.StatusInsufficientStorage, http.StatusRequestEntityTooLarge:
		return ENOSPC
	}
	return EIO
}

// ErrnoOf is the error for the system.
func ErrnoOf(err error) Errno {
	var errno Errno
	var status *StatusError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &errno):
		return errno
	case errors.As(err, &status):
		return status.Errno()
	}
	return EIO
}

// Entry is a file or a folder.
type Entry struct {
	Name     string
	Dir      bool
	Size     int64
	Modified time.Time
	// ReadOnly: it may not be changed, as its share is read-only for this
	// device or the proxy is. Only [FS] knows it; [Client] leaves it false.
	ReadOnly bool
}

// Client talks to one WebDAV server with Basic auth.
type Client struct {
	base     *url.URL
	user     string
	password string
	http     *http.Client
}

// IsLoopback says whether the address is one of this computer. The password
// is only sent there: it is the layer's own proxy.
func IsLoopback(u *url.URL) bool {
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// NewClient takes the address of the server, such as http://127.0.0.1:20001/.
func NewClient(base, user, password string) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" || u.User != nil || u.Port() == "" || !IsLoopback(u) {
		return nil, fmt.Errorf("%s is not an http address of this computer with a port", base)
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	transport := &http.Transport{
		Proxy:                 nil, // the server is on this computer
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       time.Minute,
		ResponseHeaderTimeout: 75 * time.Second, // the proxy waits for a device up to a minute
	}
	client := &http.Client{
		Transport: transport,
		// The proxy blocks them by default. Following one is never needed here.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Client{base: u, user: user, password: password, http: client}, nil
}

// URL is the address of a path, with each part escaped.
func (c *Client) URL(p string) string {
	u := *c.base
	u.Path = c.base.Path + Clean(p)
	if p == "" || p == "/" {
		u.Path += "/"
	}
	return u.String()
}

// Clean makes a path of FUSE absolute and without a trailing slash.
func Clean(p string) string {
	p = path.Clean("/" + strings.ReplaceAll(p, "\\", "/"))
	if p == "/" {
		return ""
	}
	return p
}

func (c *Client) do(method, p string, header http.Header, body io.Reader, size int64) (*http.Response, error) {
	req, err := http.NewRequest(method, c.URL(p), body)
	if err != nil {
		return nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	if body != nil {
		req.ContentLength = size
	}
	req.SetBasicAuth(c.user, c.password)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, p, err)
	}
	return resp, nil
}

// done reads what is left and fails for a code that is not in ok.
func done(resp *http.Response, method, p string, ok ...int) error {
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	for _, code := range ok {
		if resp.StatusCode == code {
			return nil
		}
	}
	return &StatusError{Method: method, Path: p, Code: resp.StatusCode}
}

const propfind = `<?xml version="1.0" encoding="utf-8"?>` +
	`<D:propfind xmlns:D="DAV:"><D:prop><D:resourcetype/><D:getcontentlength/><D:getlastmodified/></D:prop></D:propfind>`

type multistatus struct {
	Responses []struct {
		Href      string `xml:"href"`
		Propstats []struct {
			Status string `xml:"status"`
			Prop   struct {
				Type struct {
					Collection *struct{} `xml:"collection"`
				} `xml:"resourcetype"`
				Length   string `xml:"getcontentlength"`
				Modified string `xml:"getlastmodified"`
			} `xml:"prop"`
		} `xml:"propstat"`
	} `xml:"response"`
}

// Most a PROPFIND may answer. A folder of a million entries fits.
const maxPropfind = 512 << 20

// ParseMultistatus reads an answer to PROPFIND. Each entry's name is the
// last part of its href; base is the path that was asked for, whose own
// entry is returned separately.
func ParseMultistatus(body io.Reader, base string) (self *Entry, children []Entry, err error) {
	var ms multistatus
	if err := xml.NewDecoder(io.LimitReader(body, maxPropfind)).Decode(&ms); err != nil {
		return nil, nil, fmt.Errorf("the answer to PROPFIND: %w", err)
	}
	base = strings.TrimSuffix(base, "/")
	dir := base
	if dir == "" {
		dir = "/"
	}
	for _, r := range ms.Responses {
		href := r.Href
		if u, err := url.Parse(href); err == nil {
			href = u.Path // also an absolute address, already unescaped
		}
		href = strings.TrimSuffix(href, "/")
		e := Entry{Name: path.Base(href), Size: -1}
		found := false
		for _, ps := range r.Propstats {
			if ps.Status != "" && !strings.Contains(ps.Status, " 200") {
				continue
			}
			found = true
			e.Dir = e.Dir || ps.Prop.Type.Collection != nil
			if n, err := strconv.ParseInt(strings.TrimSpace(ps.Prop.Length), 10, 64); err == nil && n >= 0 {
				e.Size = n
			}
			if t, err := http.ParseTime(strings.TrimSpace(ps.Prop.Modified)); err == nil {
				e.Modified = t
			}
		}
		if !found {
			continue
		}
		if e.Dir || e.Size < 0 {
			e.Size = 0
		}
		if href == base {
			self = &e
			continue
		}
		if e.Name == "" || e.Name == "/" || e.Name == "." || e.Name == ".." || path.Dir(href) != dir {
			continue // not a child: nothing from elsewhere is shown
		}
		children = append(children, e)
	}
	return self, children, nil
}

func (c *Client) propfind(p, depth string) (*Entry, []Entry, error) {
	header := http.Header{"Depth": {depth}, "Content-Type": {"application/xml; charset=utf-8"}}
	resp, err := c.do("PROPFIND", p, header, strings.NewReader(propfind), int64(len(propfind)))
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMultiStatus {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil, nil, &StatusError{Method: "PROPFIND", Path: p, Code: resp.StatusCode}
	}
	base, _ := url.Parse(c.URL(p))
	self, children, err := ParseMultistatus(resp.Body, base.Path)
	if err != nil {
		return nil, nil, err
	}
	if self == nil {
		self = &Entry{Name: path.Base("/" + Clean(p)), Dir: true}
	}
	return self, children, nil
}

// Stat says what is at a path.
func (c *Client) Stat(p string) (Entry, error) {
	self, _, err := c.propfind(p, "0")
	if err != nil {
		return Entry{}, err
	}
	return *self, nil
}

// List gives what is in a folder.
func (c *Client) List(p string) ([]Entry, error) {
	self, children, err := c.propfind(p, "1")
	if err != nil {
		return nil, err
	}
	if !self.Dir && len(children) == 0 && Clean(p) != "" {
		return nil, ENOTDIR
	}
	return children, nil
}

// Read reads up to n bytes at off. At the end it returns fewer, or none.
func (c *Client) Read(p string, off int64, n int) ([]byte, error) {
	if n <= 0 {
		return nil, nil
	}
	header := http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", off, off+int64(n)-1)}}
	resp, err := c.do(http.MethodGet, p, header, nil, 0)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusPartialContent:
	case http.StatusOK: // the server does not know ranges
		if _, err := io.CopyN(io.Discard, resp.Body, off); err != nil {
			return nil, nil
		}
	case http.StatusRequestedRangeNotSatisfiable:
		return nil, nil
	default:
		return nil, &StatusError{Method: "GET", Path: p, Code: resp.StatusCode}
	}
	buf := make([]byte, n)
	got, err := io.ReadFull(resp.Body, buf)
	if err == io.ErrUnexpectedEOF || err == io.EOF {
		err = nil
	}
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", p, err)
	}
	return buf[:got], nil
}

// Download writes the whole file to w.
func (c *Client) Download(p string, w io.Writer) error {
	resp, err := c.do(http.MethodGet, p, nil, nil, 0)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &StatusError{Method: "GET", Path: p, Code: resp.StatusCode}
	}
	if _, err := io.Copy(w, resp.Body); err != nil {
		return fmt.Errorf("GET %s: %w", p, err)
	}
	return nil
}

// Put replaces or makes a file with size bytes from r.
func (c *Client) Put(p string, r io.Reader, size int64) error {
	if r == nil {
		r = bytes.NewReader(nil)
	}
	resp, err := c.do(http.MethodPut, p, nil, r, size)
	if err != nil {
		return err
	}
	return done(resp, "PUT", p, http.StatusOK, http.StatusCreated, http.StatusNoContent)
}

// Mkdir makes a folder.
func (c *Client) Mkdir(p string) error {
	resp, err := c.do("MKCOL", p, nil, nil, 0)
	if err != nil {
		return err
	}
	err = done(resp, "MKCOL", p, http.StatusCreated, http.StatusOK)
	var status *StatusError
	if errors.As(err, &status) && status.Code == http.StatusMethodNotAllowed {
		return EEXIST // RFC 4918: MKCOL on something that exists
	}
	return err
}

// Remove deletes a file or a folder with everything in it.
func (c *Client) Remove(p string) error {
	resp, err := c.do(http.MethodDelete, p, nil, nil, 0)
	if err != nil {
		return err
	}
	return done(resp, "DELETE", p, http.StatusOK, http.StatusNoContent, http.StatusAccepted)
}

// Move renames, and replaces what is at to.
func (c *Client) Move(from, to string) error {
	header := http.Header{"Destination": {c.URL(to)}, "Overwrite": {"T"}}
	resp, err := c.do("MOVE", from, header, nil, 0)
	if err != nil {
		return err
	}
	return done(resp, "MOVE", from, http.StatusCreated, http.StatusNoContent, http.StatusOK)
}

// The probe of [Client.CanWrite]: a PROPPATCH that sets nothing, under a
// condition that never holds, as nobody has a lock with this token.
const (
	probeIf   = "(<urn:uuid:00000000-0000-4000-8000-7461696c736f>)"
	probeBody = `<?xml version="1.0" encoding="utf-8"?><D:propertyupdate xmlns:D="DAV:"/>`
)

// CanWrite asks whether p may be changed, and changes nothing. Taildrive
// refuses every method that writes with 403 on a share that is read-only for
// this device, before it looks at anything else; so does the proxy when it is
// read-only. A share that may be changed fails the condition with 412 (or the
// empty body with 400), and nothing is written either way.
//
// An error is an answer that says neither, such as a device that is offline:
// then it is not known.
func (c *Client) CanWrite(p string) (bool, error) {
	header := http.Header{"If": {probeIf}, "Content-Type": {"application/xml; charset=utf-8"}}
	resp, err := c.do("PROPPATCH", p, header, strings.NewReader(probeBody), int64(len(probeBody)))
	if err != nil {
		return false, err
	}
	err = done(resp, "PROPPATCH", p, http.StatusMultiStatus, http.StatusOK, http.StatusNoContent)
	var status *StatusError
	if !errors.As(err, &status) {
		return err == nil, err
	}
	switch code := status.Code; {
	case code == http.StatusForbidden:
		return false, nil
	case code == http.StatusUnauthorized, code == http.StatusNotFound, code == http.StatusGone, code >= 500:
		return false, err
	}
	return true, nil // 412, 400, 423, 405: the method itself was allowed
}
