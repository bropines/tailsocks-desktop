package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// serveFlags say what to share and how, for "add" and "change".
type serveFlags struct {
	ports                    map[string]*string
	path, textFile, redirect *string
	service                  *string
	proxy                    *int
	yes                      yesFlag
}

func newServeFlags(fs *flag.FlagSet) *serveFlags {
	f := &serveFlags{
		ports: map[string]*string{},
		path:  fs.String("path", "", ""), textFile: fs.String("text-file", "", ""), redirect: fs.String("redirect", "", ""),
		service: fs.String("service", "", ""), proxy: fs.Int("proxy-protocol", 0, ""),
	}
	for _, listen := range []string{protocol.ServeHTTPS, protocol.ServeHTTP, protocol.ServeTCP, protocol.ServeTLS} {
		f.ports[listen] = fs.String(listen, "", "")
	}
	fs.Var(&f.yes, "yes", "")
	return f
}

// read changes in c what was given.
func (f *serveFlags) read(c *protocol.ServeChange) error {
	given := 0
	for listen, port := range f.ports {
		if *port == "" {
			continue
		}
		given++
		n, more, err := servePorts(*port)
		if err != nil {
			return err
		}
		c.Listen, c.Port, c.Ports = listen, n, more
	}
	if given > 1 {
		return usageError("give only one of --https, --http, --tcp and --tls")
	}
	given = 0
	for _, text := range []string{c.Target, *f.textFile, *f.redirect} {
		if text != "" {
			given++
		}
	}
	if given > 1 || given == 0 && c.From == nil {
		return usageError("give one target such as localhost:3000, or --text-file, or --redirect")
	}
	c.Redirect, c.Service = *f.redirect, serviceArg(*f.service)
	if *f.textFile != "" {
		// It is read here, as this user, and only its text is shared. If the
		// file changes later, the shared text does not.
		b, err := os.ReadFile(*f.textFile)
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return errors.New("the file of --text-file is empty")
		}
		c.Text = string(b)
	}
	return nil
}

func (a *app) serveChange(args []string) error {
	fs := a.flags()
	f := newServeFlags(fs)
	host, target := fs.String("host", "", ""), fs.String("target", "", "")
	service := fs.String("from-service", "", "")
	names, err := parse(fs, args, 2, 3)
	if err != nil {
		return err
	}
	change := protocol.ServeChange{
		Action: protocol.ServeEdit, Target: *target,
		From: &protocol.ServeRef{Host: *host, Path: names[2], Service: serviceArg(*service)},
	}
	var more []uint16
	if change.From.Port, more, err = servePorts(names[1]); err != nil {
		return err
	}
	change.Also = onPorts(more, *change.From)
	if err := f.read(&change); err != nil {
		return err
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	// What was not given stays as it is.
	return a.changeServeWith(names[0], change, f.yes, func(c *client.Client, change *protocol.ServeChange) error {
		e, err := a.serveEntry(c, change.ID, *change.From)
		if err != nil {
			return err
		}
		change.From.Host = e.Host
		if change.Listen == "" {
			change.Listen, change.Port, change.Ports = e.Listen, e.Port, more
		}
		web := change.Listen == protocol.ServeHTTPS || change.Listen == protocol.ServeHTTP
		if !set["service"] {
			change.Service = e.Service
		}
		if change.Path = *f.path; !set["path"] && web {
			change.Path = e.Path
		}
		if change.ProxyProtocol = *f.proxy; !set["proxy-protocol"] && !web {
			change.ProxyProtocol = e.ProxyProtocol
		}
		return nil
	})
}

func (a *app) servePause(args []string) error {
	fs := a.flags()
	host, service := fs.String("host", "", ""), fs.String("service", "", "")
	names, err := parse(fs, args, 2, 3)
	if err != nil {
		return err
	}
	change := protocol.ServeChange{Action: protocol.ServePause, Path: names[2], Host: *host, Service: serviceArg(*service)}
	if err := readPorts(&change, names[1]); err != nil {
		return err
	}
	return a.changeServe(names[0], change, "")
}

func (a *app) servePaused(action string, args []string) error {
	fs := a.flags()
	var yes yesFlag
	fs.Var(&yes, "yes", "")
	names, err := parse(fs, args, 2, 2)
	if err != nil {
		return err
	}
	if action == protocol.ServeForget && yes == "" {
		return usageError("this deletes the paused entry. If you want that, add --yes")
	}
	return a.changeServe(names[0], protocol.ServeChange{Action: action, Paused: names[1]}, yes)
}

func (a *app) serveCert(args []string) error {
	fs := a.flags()
	name := fs.String("name", "", "")
	yes := fs.Bool("yes", false, "")
	names, err := parse(fs, args, 2, 2)
	if err != nil {
		return err
	}
	path, err := filepath.Abs(names[1])
	if err != nil {
		return err
	}
	c, acc, err := a.openAccount(names[0], a.connect)
	if err != nil {
		return err
	}
	defer c.Close()
	if *name == "" {
		e, err := a.exposed(c, acc.ID)
		if err != nil {
			return err
		}
		*name = e.Host
	}
	fmt.Fprint(a.out, serveCertText(*name, path))
	if !*yes {
		return usageError("nothing was saved, because --yes is missing")
	}
	if err := a.call(c, protocol.MethodAccountServeCert, protocol.ServeCertParams{ID: acc.ID, Name: *name, Path: path}, nil); err != nil {
		return err
	}
	_, err = fmt.Fprintln(a.out, "Saved.")
	return err
}

func serveCertText(name, path string) string {
	name = clean(name)
	return fmt.Sprintf("This saves the certificate for %s and its private key to %s, a new file that only you can read.\n"+
		"Whoever gets that file can pretend to be %s.\n"+
		"If there is no valid certificate, it is requested from Let's Encrypt, not through the exit node. "+
		"The name then becomes public in the list of certificates.\n", name, clean(path), name)
}

func (a *app) exposed(c *client.Client, id string) (protocol.Serve, error) {
	var e protocol.Exposure
	if err := a.call(c, protocol.MethodAccountExposure, protocol.AccountParams{ID: id}, &e); err != nil {
		return protocol.Serve{}, err
	}
	if e.Serve == nil {
		return protocol.Serve{}, errors.New(e.ServeProblem)
	}
	return *e.Serve, nil
}

// serveEntry finds the only entry that fits. Without a host it may be for any
// name.
func (a *app) serveEntry(c *client.Client, id string, at protocol.ServeRef) (found protocol.ServeEntry, err error) {
	s, err := a.exposed(c, id)
	if err != nil {
		return found, err
	}
	var hosts []string
	for _, e := range s.Entries {
		ours := e.Fixed == "" || e.Fixed == protocol.ServeService && e.Service != ""
		if ours && e.Service == at.Service && e.Port == at.Port && e.Path == at.Path && (at.Host == "" || e.Host == at.Host) {
			found = e
			hosts = append(hosts, e.Host)
		}
	}
	switch len(hosts) {
	case 0:
		return found, errors.New("there is no such entry that can be changed here")
	case 1:
		return found, nil
	}
	return found, usageError("this path is there for more than one name. Choose one with --host: " + strings.Join(hosts, ", "))
}

func pausedText(s protocol.Serve) string {
	if s.PausedProblem != "" {
		return "Paused: not known, " + clean(s.PausedProblem) + "\n"
	}
	if len(s.Paused) == 0 {
		return ""
	}
	rows := [][]string{{"PAUSED", "ADDRESS", "TARGET"}}
	for _, p := range s.Paused {
		rows = append(rows, []string{p.ID, p.Entry.Address, serveTarget(p.Entry)})
	}
	return table(rows)
}
