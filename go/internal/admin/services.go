package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The services of a tailnet. The rules are those of Android's
// ServiceChanges.kt, and the requests those of its TailscaleBackend.kt
// (c2224f4b).
//
// A change replaces the whole definition. Unlike Android, we first read all of
// its fields, and send back those that we do not know, such as "annotations".
// Without its addresses, the server would want to choose new ones.
const scopeServices = "services"

// servicePaths: some tailnets only have the older ones.
type servicePaths struct {
	list, get, hosts  *endpoint
	put, del, approve *endpoint
}

func newServicePaths(name string) *servicePaths {
	all := "/api/v2/tailnet/{}/" + name
	one := all + "/{}"
	return &servicePaths{
		list: reads(scopeServices, all), get: reads(scopeServices, one), hosts: reads(scopeServices, one+"/devices"),
		put: changes(scopeServices, http.MethodPut, one), del: changes(scopeServices, http.MethodDelete, one),
		approve: changes(scopeServices, http.MethodPost, one+"/device/{}/approved"),
	}
}

var (
	tsServices    = newServicePaths("services")
	tsVIPServices = newServicePaths("vip-services")
)

var serviceActions = []string{
	protocol.AdminServiceCreate, protocol.AdminServiceEdit, protocol.AdminServiceRename, protocol.AdminServiceDelete,
	protocol.AdminServiceApprove, protocol.AdminServiceUnapprove,
}

func init() {
	one := kind{targets: 1, look: lookService, apply: applyService}
	with := func(check func(p *protocol.AdminChangeParams) error, gone bool) kind {
		k := one
		k.check, k.gone = check, gone
		return k
	}
	addKind(protocol.AdminServiceEdit, with(checkService, false))
	addKind(protocol.AdminServiceRename, with(checkServiceName, true))
	addKind(protocol.AdminServiceDelete, with(checkNothing, true))
	approval := kind{targets: 1, check: checkServiceHost, look: lookServiceHost, apply: applyServiceHost}
	addKind(protocol.AdminServiceApprove, approval)
	addKind(protocol.AdminServiceUnapprove, approval)
	addKind(protocol.AdminServiceCreate, kind{check: checkNewService, look: lookNewService, apply: applyService})
}

const (
	servicePrefix  = "svc:"
	anyServicePort = "do-not-validate"
	maxDisplayName = 64
	maxComment     = 200
)

var (
	serviceLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	servicePort  = regexp.MustCompile(`^tcp:(\d{1,5})(?:-(\d{1,5}))?$`)
)

func checkServiceName(p *protocol.AdminChangeParams) error {
	label := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(p.Value)), servicePrefix)
	if !serviceLabel.MatchString(label) {
		return errors.New("a service's name has up to 63 small letters, digits and -, and - is not at its start or end")
	}
	p.Value = servicePrefix + label
	return nil
}

func checkNewService(p *protocol.AdminChangeParams) error {
	if err := checkServiceName(p); err != nil {
		return err
	}
	if err := checkService(p); err != nil {
		return err
	}
	if p.Service.IP != "" {
		ip, err := netip.ParseAddr(p.Service.IP)
		if err != nil || !ip.Is4() {
			return errors.New("the address of a service must be an IPv4 address")
		}
	}
	return nil
}

func checkService(p *protocol.AdminChangeParams) error {
	if p.Service == nil {
		return errors.New("it does not say what the service is like")
	}
	s := *p.Service
	s.Display, s.Comment, s.IP = strings.TrimSpace(s.Display), strings.TrimSpace(s.Comment), strings.TrimSpace(s.IP)
	var err error
	if s.Tags, err = parseTags(s.Tags); err != nil {
		return err
	}
	if s.Ports, err = parsePorts(s.Ports); err != nil {
		return err
	}
	switch {
	case len([]rune(s.Display)) > maxDisplayName || clean(s.Display) != s.Display:
		return fmt.Errorf("the name to show can have up to %d characters", maxDisplayName)
	case len([]rune(s.Comment)) > maxComment || clean(s.Comment) != s.Comment:
		return fmt.Errorf("the comment can have up to %d characters", maxComment)
	case p.Action != protocol.AdminServiceCreate && s.IP != "":
		return errors.New("only a new service can get an address")
	}
	p.Service = &s
	return nil
}

// parsePorts: a number without a protocol is one of TCP, the only one there is.
func parsePorts(all []string) (out []string, err error) {
	for _, port := range all {
		if port = strings.ToLower(strings.TrimSpace(port)); port == "" {
			continue
		}
		if port[0] >= '0' && port[0] <= '9' {
			port = "tcp:" + port
		}
		if m := servicePort.FindStringSubmatch(port); m != nil {
			from, _ := strconv.Atoi(m[1]) // the pattern has only short numbers
			to := from
			if m[2] != "" {
				to, _ = strconv.Atoi(m[2])
			}
			if from < 1 || from > to || to > 65535 {
				return nil, fmt.Errorf("%.40q is no port or range of ports", port)
			}
		} else if port != anyServicePort {
			return nil, fmt.Errorf("%.40q is no port: use 443, tcp:443 or tcp:8000-8010", port)
		}
		if !slices.Contains(out, port) {
			out = append(out, port)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("a service needs at least one port")
	}
	return out, checkCount(len(out))
}

type tsServiceAnswer struct {
	Name    string   `json:"name"`
	Display string   `json:"displayName"`
	Comment string   `json:"comment"`
	IPs     []string `json:"addrs"`
	Ports   []string `json:"ports"`
	Tags    []string `json:"tags"`
}

func (a tsServiceAnswer) view() (protocol.AdminService, bool) {
	sorted := func(all []string) []string {
		out := notNil(all)
		slices.Sort(out)
		return out
	}
	return protocol.AdminService{
		Name: a.Name, Display: clean(a.Display), Comment: clean(a.Comment), IPs: cleanAll(a.IPs),
		Ports: sorted(a.Ports), Tags: sorted(a.Tags),
	}, validID(a.Name) && exact(a.IPs, a.Ports, a.Tags)
}

func servicesOf(b backend) (tailscale, error) {
	t, ok := b.(tailscale)
	if !ok {
		return t, unsupported("Headscale has no services")
	}
	return t, nil
}

// listServices also says which paths the server has.
func listServices(ctx context.Context, b backend) (all []protocol.AdminService, unread int, paths *servicePaths, err error) {
	t, err := servicesOf(b)
	if err != nil {
		return nil, 0, nil, err
	}
	paths = tsServices
	res, err := t.s.read(ctx, paths.list, request{args: []string{t.tailnet()}})
	if isMissing(err) {
		paths = tsVIPServices
		res, err = t.s.read(ctx, paths.list, request{args: []string{t.tailnet()}})
	}
	if err != nil {
		return nil, 0, nil, err
	}
	name := "services"
	if fields, err := decode[rawFields](res, "the list of services"); err != nil {
		return nil, 0, nil, err
	} else if fields["vipServices"] != nil {
		name = "vipServices"
	}
	answers, unread, err := decodeList[tsServiceAnswer](res, name)
	all, unread = views(answers, unread)
	return all, unread, paths, err
}

func readServices(ctx context.Context, b backend) ([]protocol.AdminService, int, error) {
	all, unread, _, err := listServices(ctx, b)
	return all, unread, err
}

func (c *Console) Services(ctx context.Context, p protocol.AdminListParams) (out protocol.AdminServices, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	out.Services, out.List, err = list(ctx, s, "services", maxAge(p.Refresh), readServices)
	return out, err
}

// serviceDoc is one service with all of its fields.
type serviceDoc struct {
	paths *servicePaths
	raw   rawFields
	view  protocol.AdminService
}

// readService finds it in the list first. So a 404 means that it is not there,
// and not that the tailnet has other paths.
func readService(ctx context.Context, b backend, name string) (d serviceDoc, err error) {
	all, unread, paths, err := listServices(ctx, b)
	if err != nil {
		return d, err
	}
	d.paths = paths
	if !slices.ContainsFunc(all, func(s protocol.AdminService) bool { return s.Name == name }) {
		if unread > 0 {
			return d, unclear("the list of services") // it may be one of those
		}
		return d, missing("this service is not there any more")
	}
	t := b.(tailscale) // listServices needs it too
	res, err := t.s.read(ctx, paths.get, request{args: []string{t.tailnet(), name}})
	if err != nil {
		return d, err
	}
	answer, err := decode[tsServiceAnswer](res, "the service")
	if err != nil {
		return d, err
	}
	if d.raw, err = decode[rawFields](res, "the service"); err != nil {
		return d, err
	}
	view, ok := answer.view()
	if d.view = view; !ok || view.Name != name {
		return d, unclear("the service")
	}
	return d, nil
}

// shownService is what can be chosen about a service, for the question. Its
// words are the names of the API.
func shownService(s protocol.AdminService) []string {
	out := slices.Concat(s.Ports, s.Tags)
	for _, v := range [][2]string{{"displayName", s.Display}, {"comment", s.Comment}} {
		if v[1] != "" {
			out = append(out, v[0]+"="+v[1])
		}
	}
	return out
}

func lookNewService(ctx context.Context, l *looker, _ string) (protocol.AdminPlanned, error) {
	p := l.params
	if err := l.rightTailnet(ctx); err != nil {
		return protocol.AdminPlanned{}, err
	}
	all, unread, _, err := listServices(ctx, l.b)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	if slices.ContainsFunc(all, func(s protocol.AdminService) bool { return s.Name == p.Value }) {
		// The same request would replace it.
		return protocol.AdminPlanned{}, bad(fmt.Errorf("there already is a service %s", p.Value))
	}
	if unread > 0 {
		return protocol.AdminPlanned{}, unclear("the list of services") // it may be one of those
	}
	after := protocol.AdminService{Display: p.Service.Display, Comment: p.Service.Comment, Ports: p.Service.Ports, Tags: p.Service.Tags}
	out := protocol.AdminPlanned{Name: p.Value, After: shownService(after)}
	if p.Service.IP != "" {
		out.After = append(out.After, p.Service.IP)
	}
	if slices.Contains(p.Service.Ports, anyServicePort) {
		out.Warnings = warnings(protocol.AdminWarnAnyPort)
	}
	return out, nil
}

func lookService(ctx context.Context, l *looker, name string) (protocol.AdminPlanned, error) {
	if err := l.rightTailnet(ctx); err != nil {
		return protocol.AdminPlanned{}, err
	}
	d, err := readService(ctx, l.b, name)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	out, _, err := planService(ctx, l.b, d, l.params)
	return out, err
}

// planService says what a change would do, and returns the whole new
// definition.
func planService(ctx context.Context, b backend, d serviceDoc, p protocol.AdminChangeParams) (out protocol.AdminPlanned, body rawFields, err error) {
	out = protocol.AdminPlanned{ID: d.view.Name, Name: d.view.Name}
	body = maps.Clone(d.raw)
	switch p.Action {
	case protocol.AdminServiceRename:
		out.Before, out.After = []string{d.view.Name}, []string{p.Value}
		if d.view.Name == p.Value {
			out.Skip = protocol.AdminSkipUnchanged
			return out, nil, nil
		}
		all, unread, _, err := listServices(ctx, b)
		if err != nil {
			return out, nil, err
		}
		if slices.ContainsFunc(all, func(s protocol.AdminService) bool { return s.Name == p.Value }) {
			return out, nil, bad(fmt.Errorf("there already is a service %s", p.Value))
		}
		if unread > 0 {
			return out, nil, unclear("the list of services")
		}
		body["name"] = encoded(p.Value)
	case protocol.AdminServiceEdit:
		after := protocol.AdminService{
			Display: p.Service.Display, Comment: p.Service.Comment,
			Ports: notNil(p.Service.Ports), Tags: notNil(p.Service.Tags),
		}
		slices.Sort(after.Ports)
		slices.Sort(after.Tags)
		out.Before, out.After = shownService(d.view), shownService(after)
		if slices.Equal(out.Before, out.After) {
			out.Skip = protocol.AdminSkipUnchanged
			return out, nil, nil
		}
		if slices.Contains(after.Ports, anyServicePort) && !slices.Contains(d.view.Ports, anyServicePort) {
			out.Warnings = warnings(protocol.AdminWarnAnyPort)
		}
		// Only what differs. An empty text removes the old one.
		set := func(name string, was, will any) {
			if !reflect.DeepEqual(was, will) {
				body[name] = encoded(will)
			}
		}
		set("displayName", d.view.Display, after.Display)
		set("comment", d.view.Comment, after.Comment)
		set("ports", d.view.Ports, after.Ports)
		set("tags", d.view.Tags, after.Tags)
		return out, body, nil
	}
	// A new name or none cuts off whoever uses it.
	hosts, err := readHosts(ctx, b, d.paths, d.view.Name)
	if isMissing(err) { // the service is there, so it is the request
		out.Warnings = warnings(protocol.AdminWarnHostsUnsure)
		return out, body, nil
	} else if err != nil {
		return out, nil, err
	}
	approved := 0
	for _, h := range hosts.Hosts {
		if h.Approved == nil || *h.Approved {
			approved++
		}
	}
	if approved > 0 || hosts.Unread > 0 {
		out.Warnings = []protocol.AdminWarning{{Code: protocol.AdminWarnHosts, Count: approved + hosts.Unread}}
	}
	return out, body, nil
}

// applyService makes the change in what it has just read, if the server still
// says what the user was asked about.
func applyService(ctx context.Context, b backend, c *change) (string, error) {
	t, err := servicesOf(b)
	if err != nil {
		return "", err
	}
	if c.params.Action == protocol.AdminServiceCreate {
		return "", t.createService(ctx, c)
	}
	d, err := readService(ctx, b, c.ID)
	if err != nil {
		return "", notSent(err)
	}
	planned, body, err := planService(ctx, b, d, c.params)
	if err != nil {
		return "", notSent(err)
	}
	if !reflect.DeepEqual(planned, c.AdminPlanned) {
		return "", &failure{code: protocol.CodeAdminChanged, text: "the service has just changed, and nothing was sent"}
	}
	r := request{args: []string{t.tailnet(), c.ID}}
	e := d.paths.del
	if c.params.Action != protocol.AdminServiceDelete {
		e, r.body = d.paths.put, body
	}
	_, err = t.s.write(ctx, e, r)
	return "", err
}

func (t tailscale) createService(ctx context.Context, c *change) error {
	all, unread, paths, err := listServices(ctx, t)
	if err != nil {
		return notSent(err)
	}
	if unread > 0 || slices.ContainsFunc(all, func(s protocol.AdminService) bool { return s.Name == c.params.Value }) {
		return &failure{code: protocol.CodeAdminChanged, text: "the services have just changed, and nothing was sent"}
	}
	s := c.params.Service
	body := fields{"name": c.params.Value, "ports": notNil(s.Ports)}
	if len(s.Tags) > 0 {
		body["tags"] = s.Tags
	}
	if s.IP != "" {
		body["addrs"] = []string{s.IP}
	}
	for name, value := range map[string]string{"displayName": s.Display, "comment": s.Comment} {
		if value != "" {
			body[name] = value
		}
	}
	_, err = t.s.write(ctx, paths.put, request{args: []string{t.tailnet(), c.params.Value}, body: body})
	return err
}

type tsServiceHostAnswer struct {
	ID         string          `json:"stableNodeID"`
	Approval   string          `json:"approvalLevel"`
	Configured json.RawMessage `json:"configured"`
}

func (a tsServiceHostAnswer) view() (protocol.AdminServiceHost, bool) {
	h := protocol.AdminServiceHost{ID: a.ID, Approval: clean(a.Approval)}
	yes, no := true, false
	switch {
	case a.Approval == "not-approved":
		h.Approved = &no
	case a.Approval == "approved" || strings.HasPrefix(a.Approval, "approved:"):
		h.Approved = &yes
	}
	if !isNull(a.Configured) {
		if json.Unmarshal(a.Configured, &h.Configured) != nil {
			h.Configured = string(a.Configured)
		}
		h.Configured = clean(h.Configured)
	}
	return h, validID(a.ID)
}

func readHosts(ctx context.Context, b backend, paths *servicePaths, name string) (out protocol.AdminServiceHosts, err error) {
	t, err := servicesOf(b)
	if err != nil {
		return out, err
	}
	out.At = t.s.c.now().Unix()
	res, err := t.s.read(ctx, paths.hosts, request{args: []string{t.tailnet(), name}})
	if err != nil {
		return out, err
	}
	answers, unread, err := decodeList[tsServiceHostAnswer](res, "hosts")
	if err != nil {
		return out, err
	}
	out.Hosts, out.Unread = views(answers, unread)
	return out, nil
}

// ServiceHosts are the devices that want to serve a service.
func (c *Console) ServiceHosts(ctx context.Context, p protocol.AdminOneParams) (out protocol.AdminServiceHosts, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if !validID(p.ID) {
		return out, bad(errors.New("this is no name of a service"))
	}
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	b, err := s.backend(ctx)
	if err != nil {
		return out, err
	}
	d, err := readService(ctx, b, p.ID)
	if err != nil {
		return out, err
	}
	if out, err = readHosts(ctx, b, d.paths, p.ID); err != nil {
		return out, err
	}
	devices, _ := knownPart[protocol.AdminDevice](s, protocol.AdminPartDevices, c.now())
	for n, host := range out.Hosts {
		for _, d := range devices {
			if d.ID == host.ID {
				out.Hosts[n].Name = shortName(d.Name)
			}
		}
	}
	if len(out.Hosts) > maxEntries {
		out.Unread += len(out.Hosts) - maxEntries
		out.Hosts = out.Hosts[:maxEntries]
	}
	out.Hosts = append([]protocol.AdminServiceHost{}, out.Hosts...)
	return out, nil
}

func checkServiceHost(p *protocol.AdminChangeParams) error {
	if !validID(p.Value) {
		return errors.New("the device is no ID")
	}
	return nil
}

// lookServiceHost is for one device of a service.
func lookServiceHost(ctx context.Context, l *looker, name string) (protocol.AdminPlanned, error) {
	if err := l.rightTailnet(ctx); err != nil {
		return protocol.AdminPlanned{}, err
	}
	d, err := readService(ctx, l.b, name)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	hosts, err := readHosts(ctx, l.b, d.paths, name)
	if err != nil {
		return protocol.AdminPlanned{}, err
	}
	n := slices.IndexFunc(hosts.Hosts, func(h protocol.AdminServiceHost) bool { return h.ID == l.params.Value })
	if n < 0 && hosts.Unread > 0 {
		return protocol.AdminPlanned{}, unclear("the list of the service's devices")
	}
	if n < 0 {
		return protocol.AdminPlanned{}, missing("this device does not offer the service any more")
	}
	host := hosts.Hosts[n]
	approve := l.params.Action == protocol.AdminServiceApprove
	out := protocol.AdminPlanned{ID: name, Name: name + ": " + host.ID}
	if host.Approved != nil && *host.Approved == approve {
		out.Skip = protocol.AdminSkipUnchanged
		return out, nil
	}
	others := slices.ContainsFunc(hosts.Hosts, func(h protocol.AdminServiceHost) bool {
		return h.ID != host.ID && (h.Approved == nil || *h.Approved)
	})
	if !approve && !others && hosts.Unread == 0 {
		out.Warnings = warnings(protocol.AdminWarnLastHost)
	}
	return out, nil
}

func applyServiceHost(ctx context.Context, b backend, c *change) (string, error) {
	t, err := servicesOf(b)
	if err != nil {
		return "", err
	}
	d, err := readService(ctx, b, c.ID)
	if err != nil {
		return "", notSent(err)
	}
	_, err = t.s.write(ctx, d.paths.approve, request{
		args: []string{t.tailnet(), c.ID, c.params.Value},
		body: fields{"approved": c.params.Action == protocol.AdminServiceApprove},
	})
	return "", err
}
