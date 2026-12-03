package policy

// Policy templates (F137). The files in templates/ are Android's, byte for
// byte. Their format is described in policy-templates/README.md there, and the
// rules here are those of TemplateModel.kt, TemplateRules.kt,
// TemplateConditions.kt and TemplateExpand.kt. Android can also download newer
// templates, see templateremote.go: only when the user asks, and what comes is
// only data that is checked like the built-in files.

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// TemplatesSource says where the template files come from.
const TemplatesSource = "github.com/bropines/tailsocks, policy-templates/, commit c2224f4be8167e51864d451da36895bbd815b58b"

//go:embed templates/*.json
var templateFiles embed.FS

// LocalText is a text by language ("en", "ru"). There is always an English
// one.
type LocalText map[string]string

// In returns the text in a language, or else in English.
//
//	title := t.Title.In("ru")
func (l LocalText) In(language string) string {
	if s, ok := l[language]; ok {
		return s
	}
	return l["en"]
}

// HeadscaleLevel says how much of a template Headscale takes.
type HeadscaleLevel string

const (
	HeadscaleFull    HeadscaleLevel = "full"
	HeadscalePartial HeadscaleLevel = "partial"
	HeadscaleNone    HeadscaleLevel = "none"
)

// UnmarshalJSON reads true, false, "partial", "full" or "none".
//
//	err := json.Unmarshal([]byte(`"partial"`), &level)
func (h *HeadscaleLevel) UnmarshalJSON(b []byte) error {
	switch string(b) {
	case `true`, `"full"`, `"yes"`:
		*h = HeadscaleFull
	case `false`, `"none"`, `"no"`:
		*h = HeadscaleNone
	case `"partial"`:
		*h = HeadscalePartial
	default:
		return fmt.Errorf("headscale.supported is %s", clip(string(b), 40))
	}
	return nil
}

// ParamKind says what a field of a template's form takes.
type ParamKind string

const (
	ParamSelector ParamKind = "selector" // what the slot takes, if it is in Allow
	ParamUser     ParamKind = "user"
	ParamGroup    ParamKind = "group"
	ParamTag      ParamKind = "tag"
	ParamPort     ParamKind = "port" // also a range, or *
	ParamHost     ParamKind = "host" // an IP address
	ParamCIDR     ParamKind = "cidr"
	ParamText     ParamKind = "text" // in a format
	ParamBool     ParamKind = "bool"
	ParamChoice   ParamKind = "choice" // one of Options, or several with Multi
)

func (k ParamKind) selector() bool {
	return k == ParamSelector || k == ParamUser || k == ParamGroup || k == ParamTag
}

type (
	TemplateDoc struct {
		Title LocalText `json:"title"`
		URL   string    `json:"url"`
	}
	ParamOption struct {
		Value string    `json:"value"`
		Label LocalText `json:"label"`
	}
	// TemplateParam is a field of the form. Default is a string, a list of
	// strings, or true or false.
	TemplateParam struct {
		ID       string          `json:"id"`
		Kind     ParamKind       `json:"kind"`
		Label    LocalText       `json:"label"`
		Help     LocalText       `json:"help,omitempty"`
		Required bool            `json:"required,omitempty"`
		Multi    bool            `json:"multi,omitempty"`
		Default  json.RawMessage `json:"default,omitempty"`
		Slot     Slot            `json:"slot,omitempty"`
		Allow    []SelectorKind  `json:"allow,omitempty"`
		Options  []ParamOption   `json:"options,omitempty"`
		Format   string          `json:"format,omitempty"`
	}
	// TemplateCheck looks at the policy as it is. The page shows its note
	// while it holds.
	TemplateCheck struct {
		ID      string    `json:"id"`
		Kind    string    `json:"kind"` // access-open, grant-app, node-attr or relay-devices
		Src     []string  `json:"src,omitempty"`
		Dst     []string  `json:"dst,omitempty"`
		Ports   []string  `json:"ports,omitempty"`
		Proto   string    `json:"proto,omitempty"`
		Cap     string    `json:"cap,omitempty"`
		Attrs   []string  `json:"attrs,omitempty"`
		Relays  []string  `json:"relays,omitempty"`
		Clients []string  `json:"clients,omitempty"`
		Note    LocalText `json:"note,omitempty"`
	}
	// TemplateSuggestion says where the template is offered besides the list
	// of all. Page is access, attributes or peer-relays, and Slot is empty (if
	// the page has no rules), before or after (its list).
	TemplateSuggestion struct {
		Page string `json:"page"`
		Slot string `json:"slot"`
		When string `json:"when,omitempty"`
	}
	// Template is a form and what it adds to a policy. Nothing in it is run.
	Template struct {
		Schema      int                  `json:"schema"`
		ID          string               `json:"id"`
		Version     int                  `json:"version"`
		Category    string               `json:"category"`
		Title       LocalText            `json:"title"`
		Description LocalText            `json:"description"`
		Headscale   TemplateHeadscale    `json:"headscale"`
		Docs        []TemplateDoc        `json:"docs,omitempty"`
		Suggest     []TemplateSuggestion `json:"suggest,omitempty"`
		Params      []TemplateParam      `json:"params,omitempty"`
		Checks      []TemplateCheck      `json:"checks,omitempty"`
		blocks      []value
		// Downloaded: it came from the published set, not from this program.
		Downloaded bool `json:"-"`
	}
	TemplateHeadscale struct {
		Supported HeadscaleLevel `json:"supported"`
		Note      LocalText      `json:"note,omitempty"`
	}
)

func (t *Template) param(id string) *TemplateParam {
	for i := range t.Params {
		if t.Params[i].ID == id {
			return &t.Params[i]
		}
	}
	return nil
}

// Templates returns all templates, in the order in which the page shows them.
// It only fails if the program was built with broken files. On Headscale, the
// page leaves out those with HeadscaleNone. Do not change them.
//
//	list, err := policy.Templates()
func Templates() ([]*Template, error) { return loadTemplates() }

var loadTemplates = sync.OnceValues(func() ([]*Template, error) {
	var index struct {
		Schema    int `json:"schema"`
		Templates []struct {
			ID      string `json:"id"`
			File    string `json:"file"`
			Version int    `json:"version"`
			SHA256  string `json:"sha256"`
		} `json:"templates"`
	}
	raw, err := templateFiles.ReadFile("templates/index.json")
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &index); err != nil {
		return nil, fmt.Errorf("templates/index.json: %w", err)
	}
	if index.Schema != templateSchema {
		return nil, fmt.Errorf("templates/index.json has schema %d", index.Schema)
	}
	var out []*Template
	for _, entry := range index.Templates {
		raw, err := templateFiles.ReadFile("templates/" + entry.File)
		if err != nil {
			return nil, err
		}
		if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != entry.SHA256 {
			return nil, fmt.Errorf("templates/%s is not the file in the index", entry.File)
		}
		t, err := parseTemplate(raw)
		if err != nil {
			return nil, fmt.Errorf("templates/%s: %w", entry.File, err)
		}
		if t.ID != entry.ID || t.Version != entry.Version {
			return nil, fmt.Errorf("templates/%s is %s version %d", entry.File, t.ID, t.Version)
		}
		out = append(out, t)
	}
	return out, nil
})

const (
	templateSchema   = 1
	maxTemplateItems = 50
	maxTemplateText  = 4000
	maxParamValue    = 200
)

var (
	templateID      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	paramID         = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	arraySections   = []string{"access", "acls", "grants", "ssh", "nodeAttrs", "tests", "sshTests"}
	objectSections  = []string{"groups", "tagOwners", "hosts", "ipsets", "postures", "autoApprovers"}
	templateFormats = []string{"", "any", "name", "tag-name", "login", "duration"}
	docHosts        = []string{"tailscale.com", "headscale.net", "github.com", "bropines.github.io"}
)

// parseTemplate refuses a file that could not be used in full.
func parseTemplate(raw []byte) (*Template, error) {
	var file struct {
		Template
		MinApp    json.RawMessage `json:"minApp"`
		Fragments json.RawMessage `json:"fragments"`
	}
	file.Headscale.Supported = HeadscaleFull
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	if len(file.MinApp) > 0 {
		// It names a version of the Android app, which says nothing here.
		return nil, fmt.Errorf("it needs a version of the Android app: %s", file.MinApp)
	}
	t := file.Template
	fragments, err := parseValue(string(file.Fragments))
	if err != nil {
		return nil, fmt.Errorf("fragments: %w", err)
	}
	t.blocks = []value{fragments}
	if fragments.kind == valueList {
		t.blocks = fragments.items
	}
	if problems := t.problems(); len(problems) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return &t, nil
}

// templateChecker collects what is wrong with a template.
type templateChecker struct {
	t   *Template
	out []string
}

func (c *templateChecker) bad(format string, args ...any) {
	c.out = append(c.out, fmt.Sprintf(format, args...))
}

func (t *Template) problems() []string {
	c := &templateChecker{t: t}
	if t.Schema != templateSchema || t.Version < 1 {
		c.bad("schema %d, version %d", t.Schema, t.Version)
	}
	for _, id := range []string{t.ID, t.Category} {
		if !templateID.MatchString(id) || len(id) > 64 {
			c.bad("ID %q", id)
		}
	}
	c.text("title", t.Title)
	c.text("description", t.Description)
	for _, d := range t.Docs {
		c.text("title of a page", d.Title)
		if !docURL(d.URL) {
			c.bad("link %q", d.URL)
		}
	}
	for _, s := range t.Suggest {
		if !slices.Contains([]string{"access", "attributes", "peer-relays"}, s.Page) ||
			!slices.Contains([]string{"empty", "before", "after"}, s.Slot) {
			c.bad("suggested on %q, %q", s.Page, s.Slot)
		}
		c.condition(s.When)
	}
	ids := map[string]bool{}
	for i := range t.Params {
		if p := &t.Params[i]; !paramID.MatchString(p.ID) || ids[p.ID] {
			c.bad("parameter %q", p.ID)
		}
		ids[t.Params[i].ID] = true
		c.param(&t.Params[i])
	}
	ids = map[string]bool{}
	for i := range t.Checks {
		k := &t.Checks[i]
		if !paramID.MatchString(k.ID) || ids[k.ID] {
			c.bad("check %q", k.ID)
		}
		ids[k.ID] = true
		c.check(k)
	}
	if len(t.Params) > 16 || len(t.Checks) > 16 {
		c.bad("too many parameters or checks")
	}
	items := 0
	for _, block := range t.blocks {
		items += c.block(block)
	}
	if items == 0 || items > maxTemplateItems {
		c.bad("%d items", items)
	}
	return c.out
}

func (c *templateChecker) text(what string, l LocalText) {
	if isBlank(l["en"]) {
		c.bad("%s has no English text", what)
	}
	for _, s := range l {
		if len([]rune(s)) > maxTemplateText {
			c.bad("%s is too long", what)
		}
	}
}

func docURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.User == nil && u.Port() == "" &&
		slices.ContainsFunc(docHosts, func(h string) bool {
			return u.Hostname() == h || strings.HasSuffix(u.Hostname(), "."+h)
		})
}

func (c *templateChecker) param(p *TemplateParam) {
	c.text("label of "+p.ID, p.Label)
	_, knownSlot := slotKinds[p.Slot]
	switch {
	case !slices.Contains([]ParamKind{
		ParamSelector, ParamUser, ParamGroup, ParamTag, ParamPort, ParamHost,
		ParamCIDR, ParamText, ParamBool, ParamChoice,
	}, p.Kind):
		c.bad("%s is a %q", p.ID, p.Kind)
	case p.Slot == "" && p.Kind == ParamSelector, p.Slot != "" && (!p.Kind.selector() || !knownSlot):
		c.bad("%s has slot %q", p.ID, p.Slot)
	case len(p.Allow) > 0 && p.Kind != ParamSelector:
		c.bad("%s allows %v", p.ID, p.Allow)
	case (len(p.Options) > 0) != (p.Kind == ParamChoice):
		c.bad("%s has %d options", p.ID, len(p.Options))
	case p.Multi && p.Kind == ParamBool:
		c.bad("%s is a list of switches", p.ID)
	case !slices.Contains(templateFormats, p.Format) || (p.Format != "" && p.Kind != ParamText):
		c.bad("%s has format %q", p.ID, p.Format)
	}
	for _, o := range p.Options {
		c.text("option of "+p.ID, o.Label)
	}
	if len(p.Default) == 0 {
		return
	}
	v, err := parseValue(string(p.Default))
	items, isList := v.onlyStrings()
	ok := err == nil
	switch {
	case p.Kind == ParamBool:
		ok = ok && (v.text == "true" || v.text == "false") && v.kind == valueLiteral
	case v.kind == valueString:
		items = []string{v.text}
	default:
		ok = ok && isList && p.Multi
	}
	if p.Kind == ParamChoice {
		for _, item := range items {
			ok = ok && slices.ContainsFunc(p.Options, func(o ParamOption) bool { return o.Value == item })
		}
	}
	if !ok {
		c.bad("the default of %s", p.ID)
	}
}

func (c *templateChecker) check(k *TemplateCheck) {
	ok := false
	switch k.Kind {
	case "access-open":
		ok = len(k.Src) > 0 && len(k.Dst) > 0 && len(k.Ports) > 0
	case "grant-app":
		ok = k.Cap != ""
	case "node-attr":
		ok = len(k.Attrs) > 0
	case "relay-devices":
		ok = len(k.Relays) > 0 && len(k.Clients) > 0
	}
	if !ok {
		c.bad("check %s is a %q without all it needs", k.ID, k.Kind)
	}
	for _, s := range slices.Concat(k.Src, k.Dst, k.Ports, k.Attrs, k.Relays, k.Clients, []string{k.Proto, k.Cap}) {
		c.placeholders(s, true, false)
	}
}

func (c *templateChecker) condition(s string) {
	if s == "" {
		return
	}
	cond, err := parseCondition(s)
	if err != nil {
		c.bad("%v", err)
		return
	}
	for _, name := range cond.names() {
		what, rest, _ := strings.Cut(name, ":")
		ok := false
		switch what {
		case "headscale", "tailscale":
			ok = rest == ""
		case "style":
			ok = rest == "acls" || rest == "grants"
		case "param":
			id, _, _ := strings.Cut(rest, "=")
			ok = c.t.param(id) != nil
		case "check":
			ok = slices.ContainsFunc(c.t.Checks, func(k TemplateCheck) bool { return k.ID == rest })
		}
		if !ok {
			c.bad("condition %q has %q", s, name)
		}
	}
}

// block returns how many items it has.
func (c *templateChecker) block(block value) int {
	if block.kind != valueObject {
		c.bad("a block is not an object")
		return 0
	}
	n := 0
	for _, f := range block.fields {
		switch {
		case f.key == "when":
			c.when(f.value)
		case slices.Contains(arraySections, f.key):
			if f.value.kind != valueList {
				c.bad("%s is not a list", f.key)
			}
			for _, item := range f.value.items {
				c.item(f.key, item)
			}
			n += len(f.value.items)
		case slices.Contains(objectSections, f.key):
			c.objectSection(f.key, f.value)
			n += len(f.value.fields)
		default:
			c.bad("section %q", f.key)
		}
	}
	return n
}

func (c *templateChecker) when(v value) {
	if v.kind != valueString || v.text == "" {
		c.bad("a condition is not a text")
		return
	}
	c.condition(v.text)
}

func (c *templateChecker) item(section string, item value) {
	if item.kind != valueObject {
		c.bad("an item of %s is not an object", section)
		return
	}
	generate := item.get("generate")
	if generate.kind != valueAbsent {
		_, srcOK := item.get("src").onlyStrings()
		_, dstOK := item.get("dst").onlyStrings()
		if section != "tests" || generate.text != "pair-test" || !srcOK || !dstOK || item.get("port").kind != valueString {
			c.bad("%s generates %q", section, generate.text)
		}
	}
	for _, f := range item.fields {
		switch {
		case f.key == "when":
			c.when(f.value)
		case f.key == "comment":
			if f.value.get("en").kind != valueString {
				c.bad("a comment of %s has no English text", section)
			}
			c.walk(f.value, false)
		case section == "access":
			_, isList := f.value.onlyStrings()
			if f.key == "proto" {
				isList = f.value.kind == valueString
			}
			if !isList || !slices.Contains([]string{"src", "dst", "ports", "proto", "via", "srcPosture"}, f.key) {
				c.bad("access has %q", f.key)
			}
			c.walk(f.value, false)
		default:
			c.placeholders(f.key, false, true)
			c.walk(f.value, false)
		}
	}
}

func (c *templateChecker) objectSection(section string, v value) {
	lists := func(v value) {
		for _, f := range v.fields {
			if _, ok := f.value.onlyStrings(); !ok {
				c.bad("%s of %s is not a list", f.key, section)
			}
		}
	}
	if v.kind != valueObject {
		c.bad("%s is not an object", section)
	}
	switch section {
	case "hosts":
		for _, f := range v.fields {
			if f.value.kind != valueString {
				c.bad("host %s is not a text", f.key)
			}
		}
	case "autoApprovers":
		for _, f := range v.fields {
			_, isList := f.value.onlyStrings()
			switch {
			case f.key == string(ApproveExitNode) && isList:
			case (f.key == string(ApproveRoutes) || f.key == string(ApproveServices)) && f.value.kind == valueObject:
				lists(f.value)
			default:
				c.bad("autoApprovers has %q", f.key)
			}
		}
	default:
		lists(v)
	}
	c.walk(v, false)
}

func (c *templateChecker) walk(v value, inList bool) {
	switch v.kind {
	case valueString:
		c.placeholders(v.text, inList, false)
	case valueList:
		for _, item := range v.items {
			c.walk(item, true)
		}
	case valueObject:
		for _, f := range v.fields {
			c.placeholders(f.key, false, true)
			c.walk(f.value, false)
		}
	}
}

// placeholders makes sure that each one names a parameter, and that a list is
// only where there can be one.
func (c *templateChecker) placeholders(s string, inList, isKey bool) {
	if rest := placeholder.ReplaceAllString(s, ""); strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
		c.bad("%q has a broken placeholder", s)
	}
	found := findPlaceholders(s)
	for _, p := range found {
		param := c.t.param(p.id)
		switch {
		case param == nil:
			c.bad("%q names %q, which is not a parameter", s, p.id)
		case param.Multi && !p.join && !inList && (isKey || !p.whole(s)):
			c.bad("%q has a list where there can be only one value", s)
		}
	}
}

// condition is names joined by !, &&, || and brackets.
type condition struct {
	op   string // "name", "!", "&&" or "||"
	name string
	of   []*condition
}

func (c *condition) names() []string {
	if c.op == "name" {
		return []string{c.name}
	}
	var out []string
	for _, o := range c.of {
		out = append(out, o.names()...)
	}
	return out
}

func (c *condition) eval(fact func(string) bool) bool {
	switch c.op {
	case "!":
		return !c.of[0].eval(fact)
	case "&&":
		return c.of[0].eval(fact) && c.of[1].eval(fact)
	case "||":
		return c.of[0].eval(fact) || c.of[1].eval(fact)
	}
	return fact(c.name)
}

const maxCondition = 300

var conditionToken = regexp.MustCompile(`^(?:[()!]|&&|\|\||[a-z]+(?::[A-Za-z0-9_.@*/:=+-]+)?)`)

func parseCondition(s string) (*condition, error) {
	if len(s) > maxCondition {
		return nil, fmt.Errorf("a condition is longer than %d characters", maxCondition)
	}
	p := &conditionParser{}
	for rest := strings.TrimSpace(s); rest != ""; rest = strings.TrimSpace(rest) {
		token := conditionToken.FindString(rest)
		if token == "" {
			return nil, fmt.Errorf("condition %q: cannot read %q", s, rest)
		}
		p.tokens = append(p.tokens, token)
		rest = rest[len(token):]
	}
	c := p.or()
	if c == nil || len(p.tokens) > 0 {
		return nil, fmt.Errorf("condition %q is not complete", s)
	}
	return c, nil
}

// conditionParser returns nil for what it cannot read.
type conditionParser struct{ tokens []string }

func (p *conditionParser) take(token string) bool {
	if len(p.tokens) == 0 || p.tokens[0] != token {
		return false
	}
	p.tokens = p.tokens[1:]
	return true
}

func (p *conditionParser) or() *condition { return p.join("||", p.and) }

func (p *conditionParser) and() *condition { return p.join("&&", p.unary) }

func (p *conditionParser) join(op string, next func() *condition) *condition {
	c := next()
	for c != nil && p.take(op) {
		other := next()
		if other == nil {
			return nil
		}
		c = &condition{op: op, of: []*condition{c, other}}
	}
	return c
}

func (p *conditionParser) unary() *condition {
	switch {
	case p.take("!"):
		if c := p.unary(); c != nil {
			return &condition{op: "!", of: []*condition{c}}
		}
		return nil
	case p.take("("):
		if c := p.or(); c != nil && p.take(")") {
			return c
		}
		return nil
	case len(p.tokens) == 0 || strings.Contains(")&&||", p.tokens[0]):
		return nil
	}
	c := &condition{op: "name", name: p.tokens[0]}
	p.tokens = p.tokens[1:]
	return c
}

// ParamValue is what the form has for a parameter: items, or if it is a
// switch, On.
type ParamValue struct {
	Items []string `json:"items,omitempty"`
	On    bool     `json:"on,omitempty"`
}

// Defaults returns what the form starts with.
//
//	values := t.Defaults()
//	values["who"] = policy.ParamValue{Items: []string{"group:ops"}}
func (t *Template) Defaults() map[string]ParamValue {
	out := map[string]ParamValue{}
	for i := range t.Params {
		p := &t.Params[i]
		v, _ := parseValue(string(p.Default))
		items, _ := v.onlyStrings()
		switch {
		case p.Kind == ParamBool:
			out[p.ID] = ParamValue{On: v.text == "true"}
		case v.kind == valueString:
			out[p.ID] = ParamValue{Items: []string{v.text}}
		default:
			out[p.ID] = ParamValue{Items: items}
		}
	}
	return out
}

var placeholder = regexp.MustCompile(`\{\{([a-z][a-z0-9_-]*)(\|join)?\}\}`)

// A foundPlaceholder is {{id}} or {{id|join}} in a text.
type foundPlaceholder struct {
	id         string
	join       bool
	start, end int
}

func (p *foundPlaceholder) whole(s string) bool { return p.start == 0 && p.end == len(s) }

func findPlaceholders(s string) []foundPlaceholder {
	var out []foundPlaceholder
	for _, m := range placeholder.FindAllStringSubmatchIndex(s, -1) {
		out = append(out, foundPlaceholder{id: s[m[2]:m[3]], join: m[4] >= 0, start: m[0], end: m[1]})
	}
	return out
}

// maxCombinations limits what lists in one text can become.
const maxCombinations = 10_000

// bindings put the form's values into a template. The values themselves are
// never looked at for placeholders. err is the first problem.
type bindings struct {
	t      *Template
	values map[string]ParamValue
	err    error
}

func (b *bindings) fail(format string, args ...any) {
	if b.err == nil {
		b.err = fmt.Errorf(format, args...)
	}
}

// words returns a value's items. A switch is the word true or false.
func (b *bindings) words(id string) []string {
	p := b.t.param(id)
	if p == nil {
		b.fail("there is no parameter %q", id)
		return nil
	}
	v := b.values[id]
	if p.Kind != ParamBool {
		return v.Items
	}
	if v.On {
		return []string{"true"}
	}
	return []string{"false"}
}

func (b *bindings) isSet(id string) bool {
	if p := b.t.param(id); p != nil && p.Kind == ParamBool {
		return b.values[id].On
	}
	return len(b.words(id)) > 0
}

func (b *bindings) isSwitch(id string) bool {
	p := b.t.param(id)
	return p != nil && p.Kind == ParamBool
}

func fill(s string, found []foundPlaceholder, words []string) string {
	var out strings.Builder
	at := 0
	for i, p := range found {
		out.WriteString(s[at:p.start] + words[i])
		at = p.end
	}
	return out.String() + s[at:]
}

// itemsFor expands a text in a list. One placeholder alone becomes its items.
// Text around placeholders is repeated for each combination, and the first
// placeholder changes last.
func (b *bindings) itemsFor(s string) []value {
	found := findPlaceholders(s)
	if len(found) == 0 {
		return []value{str(s)}
	}
	if p := &found[0]; p.whole(s) && !p.join {
		if b.isSwitch(p.id) {
			return []value{{kind: valueLiteral, text: b.words(p.id)[0]}}
		}
		return strs(b.words(p.id)).items
	}
	combinations := [][]string{nil}
	for _, p := range found {
		choices := b.words(p.id)
		if p.join {
			choices = []string{strings.Join(choices, ",")}
		}
		if len(combinations)*len(choices) > maxCombinations {
			b.fail("%q becomes too many items", s)
			return nil
		}
		var next [][]string
		for _, prefix := range combinations {
			for _, choice := range choices {
				next = append(next, append(slices.Clone(prefix), choice))
			}
		}
		combinations = next
	}
	var out []value
	for _, words := range combinations {
		out = append(out, str(fill(s, found, words)))
	}
	return out
}

// valueFor expands a text that is a field's value. If one placeholder is
// alone and has nothing, the field is absent.
func (b *bindings) valueFor(s string) value {
	found := findPlaceholders(s)
	if len(found) == 1 && found[0].whole(s) && !found[0].join {
		id := found[0].id
		words := b.words(id)
		switch p := b.t.param(id); {
		case b.isSwitch(id):
			return value{kind: valueLiteral, text: words[0]}
		case len(words) == 0:
			return value{}
		case p.Multi:
			return strs(words)
		}
		return str(words[0])
	}
	return str(b.textFor(s))
}

// textFor expands a text that has to stay one, such as a key.
func (b *bindings) textFor(s string) string {
	found := findPlaceholders(s)
	words := make([]string, len(found))
	for i, p := range found {
		if param := b.t.param(p.id); !p.join && param != nil && param.Multi {
			b.fail("%q has a list where there can be only one value", s)
		}
		words[i] = strings.Join(b.words(p.id), ",")
	}
	return fill(s, found, words)
}

func (b *bindings) expand(v value) value {
	switch v.kind {
	case valueString:
		return b.valueFor(v.text)
	case valueList:
		out := value{kind: valueList}
		for _, item := range v.items {
			if item.kind == valueString {
				out.items = append(out.items, b.itemsFor(item.text)...)
			} else {
				out.items = append(out.items, b.expand(item))
			}
		}
		return out
	case valueObject:
		var fields []field
		for _, f := range v.fields {
			fields = append(fields, field{b.textFor(f.key), b.expand(f.value)})
		}
		return object(fields...)
	}
	return v
}

// strings expands a list, and keeps only the strings.
func (b *bindings) strings(list []string) []string {
	var out []string
	for _, s := range list {
		for _, v := range b.itemsFor(s) {
			if v.kind == valueString {
				out = append(out, v.text)
			}
		}
	}
	return out
}

func (b *bindings) list(v value) []string {
	items, _ := v.onlyStrings()
	return b.strings(items)
}
