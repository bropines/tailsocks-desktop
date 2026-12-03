package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrive"
	"github.com/bropines/tailsocks-desktop/go/internal/taildrop"
	"tailscale.com/client/local"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/net/netutil"
	"tailscale.com/tailcfg/nodecap"
)

const (
	// drivePage is how many entries one answer has. Even with the longest
	// names it is much shorter than the longest message.
	drivePage = 200
	// driveTimeout is less than the app waits for an answer.
	driveTimeout = 50 * time.Second
)

var errDriveAround = errors.New("tailscaled does not connect to its own Taildrive by itself. Perhaps " +
	taildrive.Host + " is in a network that the kill switch allows directly. TailSocks does not go around it")

// dialDrive connects to the Taildrive of this tailscaled, through its
// LocalAPI. It is like the client's UserDial, but never connects itself.
// tailscaled can ask for that (Dial-Self), and then the address would belong
// to another Tailscale on this computer, or to a stranger in its network.
func dialDrive(ctx context.Context, lc *local.Client) (net.Conn, error) {
	conn, err := dialTailnet(ctx, lc, taildrive.Host, taildrive.Port)
	if errors.Is(err, errDialSelf) {
		return nil, errDriveAround
	}
	if err != nil {
		return nil, fmt.Errorf("tailscaled did not connect to its Taildrive: %w", err)
	}
	return conn, nil
}

// errDialSelf: tailscaled says that the address is its own computer, and does
// not connect to it.
var errDialSelf = errors.New("tailscaled does not connect to an address of this computer")

// dialTailnet connects to an address through the LocalAPI of tailscaled, in
// its network. It never connects by itself.
func dialTailnet(ctx context.Context, lc *local.Client, host, port string) (net.Conn, error) {
	var got atomic.Pointer[net.Conn]
	trace := httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { got.Store(&info.Conn) }}
	ctx = httptrace.WithClientTrace(ctx, &trace)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+apitype.LocalAPIHost+"/localapi/v0/dial", nil)
	if err != nil {
		return nil, err
	}
	req.Header = http.Header{
		"Upgrade":      {"ts-dial"},
		"Connection":   {"upgrade"},
		"Dial-Host":    {host},
		"Dial-Port":    {port},
		"Dial-Network": {"tcp"},
	}
	resp, err := lc.DoLocalRequest(req)
	if err != nil {
		return nil, err
	}
	conn := got.Load()
	body, ok := resp.Body.(io.ReadWriteCloser)
	if resp.StatusCode == http.StatusSwitchingProtocols && ok && conn != nil {
		return netutil.NewAltReadWriteCloserConn(body, *conn), nil // body may have read ahead
	}
	defer resp.Body.Close()
	if resp.Header.Get("Dial-Self") != "" {
		return nil, errDialSelf
	}
	text, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	return nil, fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(text)))
}

func (i *Instance) drive() taildrive.Client {
	return taildrive.Client{Dial: func(ctx context.Context) (net.Conn, error) { return dialDrive(ctx, i.lc) }}
}

// driveRoot is what comes before the device in a path, if this device may use
// Taildrive at all. Without the attribute tailscaled closes the connection
// and does not say why.
func (i *Instance) driveRoot(ctx context.Context) (root []string, err error) {
	if err := i.needRunning(); err != nil {
		return nil, err
	}
	st, err := i.lc.StatusWithoutPeers(ctx)
	if err != nil {
		return nil, err
	}
	if err := connected(st); err != nil {
		return nil, &taildrive.Problem{Code: protocol.DriveNotConnected, Text: err.Error()}
	}
	if st.Self == nil || !st.Self.InNetworkMap {
		return nil, &taildrive.Problem{Code: protocol.DriveNotConnected, Text: "the network is not known yet"}
	}
	if !st.Self.HasCap(nodecap.TaildriveAccess) {
		return nil, &taildrive.Problem{
			Code: protocol.DriveNotAllowed, Text: "the control server does not give this device drive:access",
		}
	}
	// Without a name, which some control servers do not give, tailscaled
	// begins with the devices.
	if st.CurrentTailnet != nil && st.CurrentTailnet.Name != "" {
		root = append(root, st.CurrentTailnet.Name)
	}
	return root, nil
}

// driveError says more about a device that did not answer.
func (i *Instance) driveError(err error, path []string) error {
	var p *taildrive.Problem
	if len(path) > 0 && errors.As(err, &p) &&
		(p.Code == protocol.DriveUnreachable || p.Code == protocol.DriveTimeout) && i.driveOffline(path[0]) {
		return &taildrive.Problem{Code: protocol.DriveOffline, Text: "the device is offline: " + p.Text}
	}
	return err
}

// driveOffline reports whether a device is known to be offline. Its Taildrive
// has the first part of its name, or all of it if it is of another tailnet. If
// several could be meant, all of them must be offline.
func (i *Instance) driveOffline(device string) bool {
	found := false
	for _, n := range i.View().Peers {
		if n.Name != device && !strings.HasPrefix(n.Name, device+".") {
			continue
		}
		if n.Online {
			return false
		}
		found = true
	}
	return found
}

// DriveList needs no i.op: it changes nothing, and the other device may take
// long to answer.
func (i *Instance) DriveList(ctx context.Context, p protocol.DriveListParams) (l protocol.DriveList, err error) {
	if err := taildrive.CheckPath(p.Path); err != nil {
		return l, err
	}
	ctx, cancel := context.WithTimeout(ctx, driveTimeout)
	defer cancel()
	root, err := i.driveRoot(ctx)
	if err == nil {
		l, err = i.drive().List(ctx, root, p.Path, p.After, drivePage)
	}
	var problem *taildrive.Problem
	if err = i.driveError(err, p.Path); errors.As(err, &problem) {
		return protocol.DriveList{Entries: []protocol.DriveEntry{}, Problem: problem.Code, Reason: problem.Text}, nil
	}
	return l, err
}

// openShared begins to download a file, see taildrop.Config.
func (i *Instance) openShared(ctx context.Context, path []string) (body io.ReadCloser, size int64, err error) {
	asking, cancel := context.WithTimeout(ctx, callTimeout)
	root, err := i.driveRoot(asking)
	cancel()
	if err == nil {
		body, size, err = i.drive().Open(ctx, root, path)
	}
	return body, size, i.driveError(err, path)
}

// DriveDownload puts a file or a folder into the queue, which goes on without
// i.op.
func (i *Instance) DriveDownload(p protocol.DriveDownloadParams) (id string, err error) {
	if p.Tree != nil {
		if err := folderPath(p.Path); err != nil {
			return "", err
		}
		if err := i.needRunning(); err != nil {
			return "", err
		}
		return i.drop.DownloadTree(p.Path, p.Folder, *p.Tree)
	}
	if len(p.Path) < 3 {
		return "", fmt.Errorf("%w: a file has a device and a share before its name", taildrive.ErrPath)
	}
	if err := taildrive.CheckPath(p.Path); err != nil {
		return "", err
	}
	if err := i.needRunning(); err != nil {
		return "", err
	}
	return i.drop.Download(p.Path, p.Folder)
}

// DriveDownloadAll is DriveDownload for each item. One that is refused does
// not stop the others, but without the folder nothing begins.
func (i *Instance) DriveDownloadAll(p protocol.DriveDownloadAllParams) (r protocol.DriveDownloadAllResult, err error) {
	if err := i.needRunning(); err != nil {
		return r, err
	}
	if _, err := taildrop.CheckFolder(p.Folder); err != nil {
		return r, err
	}
	r.Items = []protocol.DriveDownloadBegun{}
	for _, item := range p.Items {
		var begun protocol.DriveDownloadBegun
		id, err := i.DriveDownload(protocol.DriveDownloadParams{ID: p.ID, Path: item.Path, Folder: p.Folder, Tree: item.Tree})
		if err != nil {
			begun.Error = err.Error()
		} else {
			begun.Download = id
		}
		r.Items = append(r.Items, begun)
	}
	return r, nil
}

// SetDownloads works in any state, because only tailsocksd uses it.
func (i *Instance) SetDownloads(p protocol.DriveSettingsParams) error {
	return i.drop.SetDownloads(p.Folder, p.AtOnce)
}

func (i *Instance) CancelDownload(id string) { i.drop.CancelDownload(id) }
