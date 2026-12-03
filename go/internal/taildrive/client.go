// Package taildrive reads what other devices share, through the Taildrive of
// one tailscaled.
//
// tailscaled serves it as WebDAV on 100.100.100.100:8080. From a device on, it
// hands the requests to that device, which then chooses the whole answer. So
// nothing in an answer is trusted: not its size, its names or its redirects.
package taildrive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// Where tailscaled serves its Taildrive.
const (
	Host = "100.100.100.100"
	Port = "8080"
)

// ErrNotFile is about a folder that was listed as a file, or is one by now.
var ErrNotFile = errors.New("Taildrive answered 405 Method Not Allowed")

// headerTimeout is how long the other device may take to answer. Before it
// lists a folder, it opens some of the files in it.
const headerTimeout = 45 * time.Second

// maxList is enough for about 80,000 entries. tailscaled keeps the whole
// answer in its memory anyway.
var maxList int64 = 64 << 20

// Problem is an error that is known. Its Code is one of protocol.Drive....
type Problem struct{ Code, Text string }

func (p *Problem) Error() string { return p.Text }

// Client asks the Taildrive that Dial connects to, and nothing else, whatever
// an answer says.
type Client struct {
	Dial func(ctx context.Context) (net.Conn, error)
}

// do needs a path that was checked. Every request has its own connection,
// which ends with the body, so that nothing is left open when nobody looks.
// It does not ask tailscaled to end it: a Windows pipe that is closed on the
// other side could lose the end of the answer.
func (c Client) do(ctx context.Context, method string, path []string, header http.Header) (*http.Response, error) {
	return c.send(ctx, method, path, header, nil, 0)
}

// address is the whole URL of a checked path.
func address(path []string) string {
	u := url.URL{Scheme: "http", Host: net.JoinHostPort(Host, Port), Path: "/" + strings.Join(path, "/")}
	return u.String()
}

// send is do with a body of size bytes, if body is not nil.
func (c Client) send(ctx context.Context, method string, path []string, header http.Header, body io.Reader, size int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, address(path), nil)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Body, req.ContentLength = io.NopCloser(body), size
		if size == 0 {
			req.Body = http.NoBody // otherwise it would be sent in chunks
		}
	}
	req.Header = header
	transport := &http.Transport{
		DialContext:           func(ctx context.Context, _, _ string) (net.Conn, error) { return c.Dial(ctx) },
		DisableCompression:    true,
		ResponseHeaderTimeout: headerTimeout,
		IdleConnTimeout:       time.Second, // if it is idle only after the body was closed
	}
	client := http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		transport.CloseIdleConnections()
		return nil, explain(err)
	}
	resp.Body = answer{resp.Body, transport}
	return resp, nil
}

// answer is a body that has the same errors as everything else here.
type answer struct {
	io.ReadCloser
	transport *http.Transport
}

func (a answer) Read(p []byte) (int, error) {
	n, err := a.ReadCloser.Read(p)
	if err != nil && err != io.EOF {
		err = explain(err)
	}
	return n, err
}

func (a answer) Close() error {
	err := a.ReadCloser.Close()
	a.transport.CloseIdleConnections()
	return err
}

// explain leaves out the URL that the HTTP client adds to its errors.
func explain(err error) error {
	var inURL *url.Error
	if errors.As(err, &inURL) {
		err = inURL.Err
	}
	var network net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return err
	case errors.As(err, &network) && network.Timeout(): // also the end of ctx's time
		return &Problem{protocol.DriveTimeout, "no answer came in time"}
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return &Problem{protocol.DriveBroken, "the connection ended too early"}
	}
	return err
}

// status is nil for the wanted one. device says that a device was asked, and
// not only tailscaled.
func status(resp *http.Response, want int, device bool) error {
	code := ""
	switch resp.StatusCode {
	case want:
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		code = protocol.DriveDenied
	case http.StatusNotFound, http.StatusGone:
		code = protocol.DriveNotFound
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		code = protocol.DriveTimeout
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable:
		// On Windows and macOS the Tailscale app serves the files. Without it
		// the device still answers, but like this.
		if device {
			code = protocol.DriveUnreachable
		}
	}
	text := fmt.Sprintf("Taildrive answered %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	if code == "" {
		return errors.New(text)
	}
	return &Problem{code, text}
}

// List returns at most limit entries of a folder: those after another one, or
// the first ones if after is nil. root is what comes before the device.
func (c Client) List(ctx context.Context, root, path []string, after *protocol.DriveAfter, limit int) (l protocol.DriveList, err error) {
	whole, err := join(root, path)
	if err != nil {
		return l, err
	}
	// Without a body it asks for all properties. tailscaled keeps answers for
	// ten seconds and gives them to everybody, also to programs that need more
	// properties than we do.
	resp, err := c.do(ctx, "PROPFIND", whole, http.Header{"Depth": {"1"}})
	if err != nil {
		return l, err
	}
	defer resp.Body.Close()
	if err := status(resp, http.StatusMultiStatus, len(path) > 0); err != nil {
		return l, err
	}
	in := &io.LimitedReader{R: resp.Body, N: maxList}
	l, err = read(in, len(whole), after, limit)
	if in.N == 0 {
		return protocol.DriveList{}, &Problem{protocol.DriveTooLarge, "there is too much in this folder to list it"}
	}
	if err != nil {
		return protocol.DriveList{}, err
	}
	return l, nil
}

// Open begins to download a file. size is -1 if it is not known. If the body
// ends too early, reading it ends with an error.
func (c Client) Open(ctx context.Context, root, path []string) (body io.ReadCloser, size int64, err error) {
	whole, err := join(root, path)
	if err != nil {
		return nil, 0, err
	}
	resp, err := c.do(ctx, http.MethodGet, whole, http.Header{})
	if err != nil {
		return nil, 0, err
	}
	err = status(resp, http.StatusOK, true)
	if resp.StatusCode == http.StatusMethodNotAllowed {
		err = ErrNotFile
	}
	if err != nil {
		resp.Body.Close()
		return nil, 0, err
	}
	return resp.Body, resp.ContentLength, nil
}

func join(root, path []string) ([]string, error) {
	whole := append(append([]string{}, root...), path...)
	return whole, CheckPath(whole)
}
