package supervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// certTimeout is shorter than the time that the clients wait for an answer.
// Let's Encrypt usually needs some seconds.
const certTimeout = 50 * time.Second

// certName is the name whose certificate the entry uses, or "".
func (s *serveState) certName(e protocol.ServeEntry) string {
	name := ""
	switch {
	case e.Unused:
	case e.Listen == protocol.ServeHTTPS:
		name = e.Host
	case e.Listen == protocol.ServeTLS && !e.OtherName:
		name = hostOf(e.Service, s.host())
	}
	if !slices.Contains(s.status.CertDomains, name) {
		return ""
	}
	return name
}

// ServeCert writes the key and the certificate like Android, as one PEM file.
// tailscaled gives them to whoever may change its settings, which is the user
// on all systems. They go from its answer to the file and nowhere else. It
// does not wait for other operations, because it may take long.
func (i *Instance) ServeCert(ctx context.Context, p protocol.ServeCertParams) (err error) {
	ctx, cancel := context.WithTimeout(ctx, certTimeout)
	defer cancel()
	n, err := i.readServeNode(ctx)
	if err != nil {
		return err
	}
	if p.Name == "" || !slices.Contains(n.status.CertDomains, p.Name) {
		return serveError(protocol.CodeServeChanged, "the network does not offer this device a certificate for %q", webText(p.Name))
	}
	// The file comes first: if it is not possible, no certificate is needed.
	unusable := func(format string, args ...any) error {
		return serveError(protocol.CodeServeFile, format, args...)
	}
	if !filepath.IsAbs(p.Path) || strings.ContainsFunc(p.Path, unicode.IsControl) {
		return unusable("this is no whole path of a file")
	}
	f, err := createPrivate(p.Path)
	if errors.Is(err, os.ErrExist) {
		return unusable("there is already something with this name. Nothing is ever replaced, so choose another name")
	}
	if err != nil {
		return unusable("no file can be created there that only you can read: %v", err)
	}
	defer func() {
		err = errors.Join(err, f.Close())
		if err != nil {
			err = errors.Join(err, os.Remove(p.Path))
		}
	}()
	cert, key, err := i.lc.CertPair(ctx, p.Name)
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("tailscaled did not get the certificate in time, so nothing was saved. Try again later")
	}
	if err != nil {
		return fmt.Errorf("tailscaled has no certificate: %s", webText(err.Error()))
	}
	if _, err := f.Write(append(key, cert...)); err != nil {
		return err
	}
	return f.Sync()
}
