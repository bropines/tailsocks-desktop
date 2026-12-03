package admin

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/policy"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// The logs of a tailnet. Both are read in short spans, the newest one first,
// as in Android's AuditLogReader.kt (c2224f4b): the server needs longer for
// more of them, and an answer has a limit. Only one is read at a time for each
// profile, and nothing of it stays in the layer. Android has no flow logs.
//
// What one request lacks would look like a quiet time. So a span is in the
// answer as a whole, or an error ends the call.
var (
	tsAuditLog = reads("logs:configuration", "/api/v2/tailnet/{}/logging/configuration")
	tsFlowLog  = reads("logs:network", "/api/v2/tailnet/{}/logging/network")
)

const (
	maxEvents = 1000 // of one answer, also of flows
	logTime   = 20 * time.Second

	auditSpan    = 24 * time.Hour
	longestAudit = 30 * 24 * time.Hour
	flowSpan     = 5 * time.Minute
	longestFlow  = 24 * time.Hour

	maxChanges    = 40 // of one event
	maxFilterText = 200
)

// checkRange returns the range as whole seconds.
func checkRange(p protocol.AdminLogParams, now time.Time, longest time.Duration) (from, until int64, err error) {
	from, until = p.From, p.Until
	if until == 0 || until > now.Unix() {
		until = now.Unix()
	}
	switch {
	case from <= 0 || from >= until:
		return 0, 0, errors.New("the start of the log must be before its end")
	case until-from > int64(longest/time.Second):
		return 0, 0, fmt.Errorf("up to %d hours of this log can be read at a time", int(longest.Hours()))
	}
	return from, until, nil
}

// readLog reads the raw entries of a range. done is true if those that it got
// are enough.
func (s *session) readLog(
	ctx context.Context, e *endpoint, filter url.Values, from, until int64, span time.Duration,
	add func(entry json.RawMessage) bool, done func() bool,
) (log protocol.AdminLogged, err error) {
	b, err := s.backend(ctx)
	if err != nil {
		return log, err
	}
	t, ok := b.(tailscale)
	if !ok {
		return log, unsupported("Headscale has no such log")
	}
	log.From, log.Until = until, until
	began := s.c.now()
	last := map[[sha256.Size]byte]bool{} // the entries of the span before
	for log.From > from && (log.From == until || !done() && s.c.now().Sub(began) < logTime) {
		start := max(from, log.From-int64(span/time.Second))
		query := url.Values{"start": {rfc3339(start)}, "end": {rfc3339(log.From)}}
		for key, values := range filter {
			query[key] = values
		}
		res, err := t.s.read(ctx, e, request{args: []string{t.tailnet()}, query: query})
		if err != nil {
			return log, err
		}
		entries, unread, err := decodeList[json.RawMessage](res, "logs")
		if err != nil {
			return log, err
		}
		// Two spans meet at a whole second, which may be in both of them.
		these := map[[sha256.Size]byte]bool{}
		for _, entry := range entries {
			sum := sha256.Sum256(entry)
			these[sum] = true
			if !last[sum] && !add(entry) {
				unread++
			}
		}
		log.Unread += unread
		log.From, last = start, these
	}
	return log, nil
}

func rfc3339(at int64) string { return time.Unix(at, 0).UTC().Format(time.RFC3339) }

// newest sorts the entries and leaves out those that are too many. The next
// answer must begin with those, so none may be left out of a second if
// another one of it is there.
func newest[T any](all []T, most int, at func(T) int64, log *protocol.AdminLogged) []T {
	slices.SortStableFunc(all, func(a, b T) int { return cmp.Compare(at(b), at(a)) })
	if len(all) <= most {
		return all
	}
	first := at(all[most]) // of those that are too many
	from := func(second int64) int {
		n := slices.IndexFunc(all, func(e T) bool { return at(e) < second })
		if n < 0 {
			return len(all)
		}
		return n
	}
	if n := from(first + 1); n > 0 {
		log.From = max(log.From, first+1)
		return all[:n]
	}
	log.From, log.Cut = max(log.From, first), from(first)-most
	return all[:most]
}

// logs lets a profile read one log at a time.
func (s *session) logs(read func() error) error {
	if !s.log.TryLock() {
		return &failure{code: protocol.CodeState, text: "another log of this profile is still being read"}
	}
	defer s.log.Unlock()
	return read()
}

type tsEventAnswer struct {
	Time   string `json:"eventTime"`
	Origin string `json:"origin"`
	Actor  struct {
		ID    string `json:"id"`
		Type  string `json:"type"`
		Login string `json:"loginName"`
		Name  string `json:"displayName"`
	} `json:"actor"`
	Target struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Type     string `json:"type"`
		Property string `json:"property"`
	} `json:"target"`
	Action  string          `json:"action"`
	Old     json.RawMessage `json:"old"`
	New     json.RawMessage `json:"new"`
	Details string          `json:"actionDetails"`
	Error   string          `json:"error"`
	at      int64
}

func (c *Console) AuditLog(ctx context.Context, p protocol.AdminLogParams) (out protocol.AdminAuditLog, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	from, until, err := checkRange(p, c.now(), longestAudit)
	if err != nil {
		return out, bad(err)
	}
	filter, err := auditFilter(p)
	if err != nil {
		return out, bad(err)
	}
	out.Entries = []protocol.AdminEvent{}
	err = s.logs(func() error {
		var all []tsEventAnswer
		add := func(raw json.RawMessage) bool {
			var e tsEventAnswer
			err := json.Unmarshal(raw, &e)
			if e.at = unix(e.Time); err != nil || e.at == 0 {
				return false
			}
			all = append(all, e)
			return true
		}
		out.Log, err = s.readLog(ctx, tsAuditLog, filter, from, until, auditSpan, add, func() bool { return len(all) >= maxEvents })
		if err != nil {
			return err
		}
		for _, e := range newest(all, maxEvents, func(e tsEventAnswer) int64 { return e.at }, &out.Log) {
			out.Entries = append(out.Entries, e.view(s))
		}
		return nil
	})
	if err != nil {
		return protocol.AdminAuditLog{}, err
	}
	return out, nil
}

var (
	eventName = regexp.MustCompile(`^[A-Z0-9_]+(\.[A-Z0-9_]+){1,2}$`)
	actorID   = regexp.MustCompile(`^[un][A-Za-z0-9]{8,}(CNTRL|DEVEL)$`)
)

// auditFilter follows Android's AuditLogFilters.kt (c2224f4b): what is no ID
// is searched for in the actor's login and name.
func auditFilter(p protocol.AdminLogParams) (url.Values, error) {
	out := url.Values{}
	for name, value := range map[string]string{"actor": p.Actor, "target": p.Target, "event": p.Event} {
		value = strings.TrimSpace(value)
		switch {
		case value == "":
			continue
		case len(value) > maxFilterText || clean(value) != value:
			return nil, errors.New("the text to search for is too long, or has control characters")
		case name == "event" && !eventName.MatchString(value):
			return nil, errors.New("an event looks like NODE.UPDATE or NODE.UPDATE.MACHINE_NAME")
		case name == "actor" && !strings.HasPrefix(value, "~") && !actorID.MatchString(value):
			value = "~" + value
		}
		out.Set(name, value)
	}
	return out, nil
}

func localTime(at int64) string { return time.Unix(at, 0).Local().Format("2006-01-02 15:04:05") }

func (e tsEventAnswer) view(s *session) protocol.AdminEvent {
	show := func(text string) string { return s.clean(masked(text), "") }
	out := protocol.AdminEvent{
		At: e.at, Local: localTime(e.at), Origin: show(e.Origin),
		Actor: show(cmp.Or(e.Actor.Login, e.Actor.Name, e.Actor.ID)), ActorType: show(e.Actor.Type),
		Action: show(e.Action), Type: show(e.Target.Type), Target: show(cmp.Or(e.Target.Name, e.Target.ID)),
		Property: show(e.Target.Property), Details: show(e.Details), Error: show(e.Error),
	}
	before, errBefore := jsonValue(e.Old)
	after, errAfter := jsonValue(e.New)
	if errBefore != nil || errAfter != nil {
		out.Cut = 1 // it is there, but cannot be shown
		return out
	}
	d := differ{show: show, hidden: secretName.MatchString(e.Target.Property)}
	d.compare("", before, after)
	out.Changes, out.Cut = d.changes, d.cut
	return out
}

// jsonValue keeps numbers as they are. Nothing and null are nil.
func jsonValue(raw json.RawMessage) (v any, err error) {
	if isNull(raw) {
		return nil, nil
	}
	in := json.NewDecoder(bytes.NewReader(raw))
	in.UseNumber()
	err = in.Decode(&v)
	return v, err
}

var (
	anyAddress = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]{1,20}:(?:\\?/){2}[^\s"'<>]+`)
	anyKey     = regexp.MustCompile(`(?i)\b((?:ts|hs)key-[a-z]{1,20})-[a-z0-9_-]+`)
	secretName = regexp.MustCompile(`(?i)secret|password|passphrase|token|credential|private_?key`)
)

// masked hides what may be like a password: more of an address than its host,
// see webhooks.go, and the keys of Tailscale and Headscale.
func masked(text string) string {
	text = anyAddress.ReplaceAllStringFunc(text, func(found string) string {
		u, err := url.Parse(strings.ReplaceAll(found, `\/`, "/"))
		switch {
		case err != nil || u.Hostname() == "":
			return "***"
		case u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "":
			return found
		}
		return u.Scheme + "://" + u.Host + "/***"
	})
	return anyKey.ReplaceAllString(text, "$1-***")
}

// differ compares two values as Android's AuditDiff.kt (c2224f4b) does: lists
// of simple values as sets, objects by their keys, and texts by their lines.
type differ struct {
	show    func(string) string
	hidden  bool // the value itself is a secret
	changes []protocol.AdminEventChange
	cut     int
}

func (d *differ) add(path string, before, after *string) {
	if len(d.changes) == maxChanges {
		d.cut++
		return
	}
	text := func(s *string) string {
		switch {
		case s == nil:
			return ""
		case d.hidden || secretName.MatchString(path):
			return "***"
		case *s == "":
			return `""`
		}
		return d.show(*s)
	}
	d.changes = append(d.changes, protocol.AdminEventChange{Path: d.show(path), Before: text(before), After: text(after)})
}

// value adds all that is only on one side.
func (d *differ) value(path string, v any, isNew bool) {
	one := func(path string, v any) {
		if text := rendered(v); isNew {
			d.add(path, nil, &text)
		} else {
			d.add(path, &text, nil)
		}
	}
	object, isObject := v.(map[string]any)
	all, isList := v.([]any)
	switch {
	case v == nil:
	case isObject && len(object) > 0:
		for _, key := range sortedKeys(object) {
			d.value(under(path, key), object[key], isNew)
		}
	case isList && simple(all):
		for _, v := range all {
			one(path, v)
		}
	default:
		one(path, v)
	}
}

func (d *differ) compare(path string, a, b any) {
	switch {
	case a == nil:
		d.value(path, b, true)
		return
	case b == nil:
		d.value(path, a, false)
		return
	}
	if reflect.DeepEqual(a, b) { // also the secrets, which are not shown
		return
	}
	switch a := a.(type) {
	case string:
		if b, ok := b.(string); ok && strings.Contains(a+b, "\n") {
			d.lines(path, a, b)
			return
		}
	case []any:
		if b, ok := b.([]any); ok {
			d.lists(path, a, b)
			return
		}
	case map[string]any:
		if b, ok := b.(map[string]any); ok {
			keys := slices.Concat(sortedKeys(a), sortedKeys(b))
			slices.Sort(keys)
			for _, key := range slices.Compact(keys) {
				d.compare(under(path, key), a[key], b[key])
			}
			return
		}
	}
	x, y := rendered(a), rendered(b)
	d.add(path, &x, &y)
}

func (d *differ) lists(path string, a, b []any) {
	if !simple(a) || !simple(b) {
		for n := range max(len(a), len(b)) {
			var x, y any
			if n < len(a) {
				x = a[n]
			}
			if n < len(b) {
				y = b[n]
			}
			d.compare(fmt.Sprintf("%s[%d]", path, n), x, y)
		}
		return
	}
	without := func(all, other []any) (out []any) {
		for _, v := range all {
			same := func(w any) bool { return v == w }
			if !slices.ContainsFunc(other, same) && !slices.ContainsFunc(out, same) {
				out = append(out, v)
			}
		}
		return out
	}
	gone, added := without(a, b), without(b, a)
	d.value(path, gone, false)
	d.value(path, added, true)
	if len(gone) == 0 && len(added) == 0 { // only the order, or how often one is there
		x, y := rendered(a), rendered(b)
		d.add(path, &x, &y)
	}
}

func (d *differ) lines(path, a, b string) {
	for _, line := range policy.DiffLines(a, b).Rows {
		if strings.TrimSpace(line.Text) == "" {
			continue
		}
		switch line.Kind {
		case policy.LineRemoved:
			d.add(path, &line.Text, nil)
		case policy.LineAdded:
			d.add(path, nil, &line.Text)
		}
	}
}

func under(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func sortedKeys(object map[string]any) []string {
	var out []string
	for key := range object {
		out = append(out, key)
	}
	slices.Sort(out)
	return out
}

// simple says that the values can be compared with ==.
func simple(all []any) bool {
	return !slices.ContainsFunc(all, func(v any) bool {
		switch v.(type) {
		case []any, map[string]any:
			return true
		}
		return false
	})
}

// rendered is a value in one line. A secret in an object inside of a list is
// not found by its path, so it is hidden here.
func rendered(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return string(encoded(withoutSecrets(v)))
}

func withoutSecrets(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for key, value := range v {
			if out[key] = withoutSecrets(value); secretName.MatchString(key) && value != nil {
				out[key] = "***"
			}
		}
		return out
	case []any:
		out := []any{}
		for _, value := range v {
			out = append(out, withoutSecrets(value))
		}
		return out
	}
	return v
}

type tsFlowAnswer struct {
	Logged string `json:"logged"`
	Start  string `json:"start"`
	End    string `json:"end"`
	NodeID string `json:"nodeId"`
	Node   struct {
		Name string `json:"name"`
	} `json:"srcNode"`
	Virtual  []tsTraffic `json:"virtualTraffic"`
	Subnet   []tsTraffic `json:"subnetTraffic"`
	Exit     []tsTraffic `json:"exitTraffic"`
	Physical []tsTraffic `json:"physicalTraffic"`
}

type tsTraffic struct {
	Proto int    `json:"proto"`
	Src   string `json:"src"`
	Dst   string `json:"dst"`
	Sent  uint64 `json:"txBytes"`
	Got   uint64 `json:"rxBytes"`
}

func (c *Console) FlowLog(ctx context.Context, p protocol.AdminLogParams) (out protocol.AdminFlowLog, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.session(p.Profile)
	if err != nil {
		return out, err
	}
	from, until, err := checkRange(p, c.now(), longestFlow)
	if err != nil {
		return out, bad(err)
	}
	if p.Actor != "" || p.Target != "" || p.Event != "" {
		return out, bad(errors.New("this log cannot be searched"))
	}
	names := map[string]string{}
	devices, _ := knownPart[protocol.AdminDevice](s, protocol.AdminPartDevices, c.now())
	for _, d := range devices {
		names[d.ID] = shortName(d.Name)
	}
	err = s.logs(func() error {
		all := []protocol.AdminFlow{}
		add := func(raw json.RawMessage) bool {
			var e tsFlowAnswer
			err := json.Unmarshal(raw, &e)
			// The range is about when the server got it.
			at := cmp.Or(unix(e.Logged), unix(e.End), unix(e.Start))
			if err != nil || at == 0 {
				return false
			}
			device := clean(cmp.Or(shortName(e.Node.Name), names[e.NodeID], e.NodeID))
			for _, traffic := range []struct {
				kind string
				all  []tsTraffic
			}{
				{protocol.AdminFlowVirtual, e.Virtual},
				{protocol.AdminFlowSubnet, e.Subnet},
				{protocol.AdminFlowExit, e.Exit},
				{protocol.AdminFlowPhysical, e.Physical},
			} {
				for _, f := range traffic.all {
					all = append(all, protocol.AdminFlow{
						At: at, Local: localTime(at), Device: device, Kind: traffic.kind, Proto: f.Proto,
						Src: clean(f.Src), Dst: clean(f.Dst), Sent: f.Sent, Got: f.Got,
					})
				}
			}
			return true
		}
		out.Log, err = s.readLog(ctx, tsFlowLog, nil, from, until, flowSpan, add, func() bool { return len(all) >= maxEvents })
		if err != nil {
			return err
		}
		out.Flows = slices.Clone(newest(all, maxEvents, func(f protocol.AdminFlow) int64 { return f.At }, &out.Log))
		out.Collecting = s.collecting(ctx)
		return nil
	})
	if err != nil {
		return protocol.AdminFlowLog{}, err
	}
	return out, nil
}

// collecting is nil if the setting cannot be read.
func (s *session) collecting(ctx context.Context) *bool {
	b, err := s.backend(ctx)
	if err != nil {
		return nil
	}
	all, _, err := readSettings(ctx, b)
	if err != nil {
		return nil
	}
	for _, setting := range all {
		if setting.Name == settingFlowLogs {
			on := setting.Value == "true"
			return &on
		}
	}
	return nil
}
