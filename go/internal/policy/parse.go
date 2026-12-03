package policy

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tailscale/hujson"
)

// The limits of a file. A real policy is far below them. hujson calls itself
// for each level and Go cannot recover from a full stack, so the depth is
// checked before hujson sees the text.
const (
	MaxSize   = 1 << 20 // bytes
	MaxDepth  = 64      // objects and lists inside each other
	MaxValues = 100_000 // counted by commas and brackets
)

// IssueKind says why a text is not a policy file.
type IssueKind string

const (
	IssueEmpty               IssueKind = "empty"
	IssueTooLarge            IssueKind = "too_large"
	IssueTooDeep             IssueKind = "too_deep"
	IssueTooManyValues       IssueKind = "too_many_values"
	IssueEncoding            IssueKind = "encoding" // not UTF-8
	IssueUnterminatedString  IssueKind = "unterminated_string"
	IssueUnterminatedComment IssueKind = "unterminated_comment"
	// A // comment on the last line needs a newline after it. Otherwise
	// hujson refuses the file. Android does not check that.
	IssueCommentNewline IssueKind = "comment_needs_newline"
	IssueUnclosed       IssueKind = "unclosed"   // the bracket in Text
	IssueMismatched     IssueKind = "mismatched" // it closes another kind of bracket, from OtherLine
	IssueMissingColon   IssueKind = "missing_colon"
	IssueMissingComma   IssueKind = "missing_comma"
	IssueUnexpected     IssueKind = "unexpected" // what is in Text
	IssueNotAnObject    IssueKind = "not_an_object"
)

// Issue is the first reason why a text is not a policy file. Line and Column
// start at 1, and a column is one character (not a byte).
type Issue struct {
	Kind      IssueKind `json:"kind"`
	Line      int       `json:"line"`
	Column    int       `json:"column"`
	Text      string    `json:"text,omitempty"`
	OtherLine int       `json:"otherLine,omitempty"`
}

func (i *Issue) Error() string {
	s := fmt.Sprintf("line %d, column %d: %s", i.Line, i.Column, strings.ReplaceAll(string(i.Kind), "_", " "))
	if i.Text != "" {
		s += fmt.Sprintf(" (%s)", i.Text)
	}
	return s
}

type kind byte

const (
	kindObject kind = iota + 1
	kindList
	kindString
	kindNumber
	kindBool
	kindNull
)

// A node is a value and the bytes that it is written in.
type node struct {
	kind       kind
	start, end int
	// A string without its quotes and escapes, or a number, true, false or null.
	text    string
	members []member
}

// A member is a field of an object, or an item of a list, where key is empty
// and keyStart and keyEnd are the start of the value. comma is the offset of
// the comma after it, or -1.
type member struct {
	key              string
	keyStart, keyEnd int
	value            *node
	comma            int
}

func (m *member) start() int { return m.keyStart }

func (m *member) end() int {
	if m.comma >= 0 {
		return m.comma + 1
	}
	return m.value.end
}

func (n *node) container() bool { return n != nil && (n.kind == kindObject || n.kind == kindList) }

// openAt and closeAt are the offsets of a container's brackets.
func (n *node) openAt() int  { return n.start }
func (n *node) closeAt() int { return n.end - 1 }

// indexOf finds a field. The last one of a name counts, as in Go's decoder.
func (n *node) indexOf(key string) int {
	if n == nil || n.kind != kindObject {
		return -1
	}
	for i := len(n.members) - 1; i >= 0; i-- {
		if n.members[i].key == key {
			return i
		}
	}
	return -1
}

func (n *node) field(key string) *node {
	if i := n.indexOf(key); i >= 0 {
		return n.members[i].value
	}
	return nil
}

// duplicateKeys returns the keys that are there more than once, in the order
// of the file.
func (n *node) duplicateKeys() []string {
	if n == nil || n.kind != kindObject {
		return nil
	}
	count := map[string]int{}
	var out []string
	for i := range n.members {
		key := n.members[i].key
		if count[key]++; count[key] == 2 {
			out = append(out, key)
		}
	}
	return out
}

// File is a policy file that was read. It never changes: an edit makes a new
// text.
type File struct {
	text  string
	root  *node
	lines lineIndex
}

// Text returns the file, byte for byte as it was parsed.
//
//	text := f.Text()
func (f *File) Text() string { return f.text }

// Parse reads a policy file. Its error is always an *Issue.
//
//	f, err := policy.Parse(text)
//	var issue *policy.Issue
//	if errors.As(err, &issue) {
//		fmt.Println(issue.Line, issue.Column, issue.Kind)
//	}
func Parse(text string) (*File, error) {
	f, issue := parse(text)
	if issue != nil {
		return nil, issue
	}
	return f, nil
}

func parse(text string) (*File, *Issue) {
	root, lines, issue := parseAny(text)
	if issue != nil {
		return nil, issue
	}
	if root.kind != kindObject {
		return nil, lines.issue(text, IssueNotAnObject, root.start, "")
	}
	return &File{text: text, root: root, lines: lines}, nil
}

// parseAny reads any value, not only an object.
func parseAny(text string) (*node, lineIndex, *Issue) {
	if len(text) > MaxSize {
		return nil, nil, &Issue{Kind: IssueTooLarge, Line: 1, Column: 1}
	}
	lines := newLineIndex(text)
	if issue := prescan(text, lines); issue != nil {
		return nil, lines, issue
	}
	v, err := hujson.Parse([]byte(text))
	if err != nil {
		return nil, lines, parseError(text, lines, err)
	}
	return build(&v), lines, nil
}

// prescan finds what hujson cannot survive (too deep) or describes poorly:
// for a bracket that was never closed it names the end of the file. It is not
// a parser: it only knows strings, comments and brackets.
func prescan(text string, lines lineIndex) *Issue {
	if !utf8.ValidString(text) {
		for i := 0; i < len(text); {
			r, n := utf8.DecodeRuneInString(text[i:])
			if r == utf8.RuneError && n == 1 {
				return lines.issue(text, IssueEncoding, i, "")
			}
			i += n
		}
	}
	var open []int
	values, empty := 0, true
	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case isSpace(c):
			i++
			continue
		case strings.HasPrefix(text[i:], "//"):
			n := strings.IndexByte(text[i:], '\n')
			if n < 0 {
				return lines.issue(text, IssueCommentNewline, i, "")
			}
			i += n + 1
			continue
		case strings.HasPrefix(text[i:], "/*"):
			n := strings.Index(text[i+2:], "*/")
			if n < 0 {
				return lines.issue(text, IssueUnterminatedComment, i, "")
			}
			i += n + 4
			continue
		}
		empty = false
		switch c {
		case '"':
			end := stringEnd(text, i)
			if end < 0 {
				return lines.issue(text, IssueUnterminatedString, i, "")
			}
			i = end
			continue
		case '{', '[':
			if len(open) == MaxDepth {
				return lines.issue(text, IssueTooDeep, i, "")
			}
			open = append(open, i)
			values++
		case '}', ']':
			if len(open) == 0 {
				return lines.issue(text, IssueUnexpected, i, text[i:i+1])
			}
			last := open[len(open)-1]
			if (text[last] == '{') != (c == '}') {
				issue := lines.issue(text, IssueMismatched, i, text[i:i+1])
				issue.OtherLine = lines.line(last)
				return issue
			}
			open = open[:len(open)-1]
		case ',':
			values++
		}
		if values > MaxValues {
			return lines.issue(text, IssueTooManyValues, i, "")
		}
		i++
	}
	if len(open) > 0 {
		last := open[len(open)-1]
		return lines.issue(text, IssueUnclosed, last, text[last:last+1])
	}
	if empty {
		return &Issue{Kind: IssueEmpty, Line: 1, Column: 1}
	}
	return nil
}

// stringEnd returns the offset after the string that starts at the offset, or
// -1 if it does not end on its line.
func stringEnd(text string, at int) int {
	for i := at + 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		case '\n':
			return -1
		}
	}
	return -1
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

// hujson has no type for its errors.
var hujsonError = regexp.MustCompile(`(?s)^hujson: line (\d+), column (\d+): (.*)$`)

func parseError(text string, lines lineIndex, err error) *Issue {
	at, what := 0, err.Error()
	if m := hujsonError.FindStringSubmatch(what); m != nil {
		line, _ := strconv.Atoi(m[1])
		column, _ := strconv.Atoi(m[2])
		at, what = lines.offset(line)+column-1, m[3]
	}
	switch {
	case strings.Contains(what, "after object name"):
		return lines.issue(text, IssueMissingColon, at, "")
	case strings.Contains(what, "after object value"), strings.Contains(what, "after array value"):
		return lines.issue(text, IssueMissingComma, at, "")
	}
	return lines.issue(text, IssueUnexpected, at, strings.TrimPrefix(what, "invalid literal: "))
}

func build(v *hujson.Value) *node {
	n := &node{start: v.StartOffset, end: v.EndOffset}
	switch x := v.Value.(type) {
	case *hujson.Object:
		n.kind = kindObject
		n.members = make([]member, len(x.Members))
		for i := range x.Members {
			m := &x.Members[i]
			key, _ := m.Name.Value.(hujson.Literal)
			n.members[i] = member{
				key: key.String(), keyStart: m.Name.StartOffset, keyEnd: m.Name.EndOffset,
				value: build(&m.Value), comma: commaAfter(&m.Value, i == len(x.Members)-1),
			}
		}
	case *hujson.Array:
		n.kind = kindList
		n.members = make([]member, len(x.Elements))
		for i := range x.Elements {
			e := &x.Elements[i]
			n.members[i] = member{
				keyStart: e.StartOffset, keyEnd: e.StartOffset,
				value: build(e), comma: commaAfter(e, i == len(x.Elements)-1),
			}
		}
	case hujson.Literal:
		n.text = x.String()
		switch x.Kind() {
		case '"':
			n.kind = kindString
		case '0':
			n.kind = kindNumber
		case 't', 'f':
			n.kind = kindBool
		default:
			n.kind = kindNull
		}
	}
	return n
}

// commaAfter follows hujson: the last member has a comma only if its
// AfterExtra is not nil. Without a comma that space belongs to the container.
func commaAfter(v *hujson.Value, last bool) int {
	if last && v.AfterExtra == nil {
		return -1
	}
	return v.EndOffset + len(v.AfterExtra)
}

// lineIndex holds the offsets where lines start.
type lineIndex []int

func newLineIndex(text string) lineIndex {
	l := lineIndex{0}
	for i := range len(text) {
		if text[i] == '\n' {
			l = append(l, i+1)
		}
	}
	return l
}

// line returns the line, from 1, of an offset.
func (l lineIndex) line(offset int) int {
	i, found := slices.BinarySearch(l, offset)
	if found {
		return i + 1
	}
	return i
}

// offset returns where a line, from 1, starts. It is always in the text.
func (l lineIndex) offset(line int) int {
	return l[min(max(line, 1), len(l))-1]
}

func (l lineIndex) issue(text string, kind IssueKind, at int, found string) *Issue {
	at = min(max(at, 0), len(text))
	line := l.line(at)
	return &Issue{
		Kind: kind, Line: line, Text: clip(found, 60),
		Column: utf8.RuneCountInString(text[l.offset(line):at]) + 1,
	}
}

// maxText limits each name from a policy or a tailnet in a result.
const maxText = 300

// These are numbers because they cannot be seen in the code.
const (
	lineSeparator      = 0x2028
	paragraphSeparator = 0x2029
)

// clip makes a text safe to show on one line: control characters, and those
// that change the direction of the text, become spaces.
func clip(s string, limit int) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n == limit {
			b.WriteString("…")
			break
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == lineSeparator || r == paragraphSeparator {
			r = ' '
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// Meaning returns what the file says as one text: keys are sorted, and
// comments, commas, layout and the spelling of numbers are gone. Two files
// with the same meaning are the same policy. So this also shows whether the
// server kept what was sent.
//
//	same := before.Meaning() == after.Meaning()
func (f *File) Meaning() string { return meaning(f.root) }

func meaning(n *node) string {
	var b strings.Builder
	writeMeaning(&b, n)
	return b.String()
}

func writeMeaning(b *strings.Builder, n *node) {
	switch {
	case n == nil:
		b.WriteString("null")
	case n.kind == kindObject:
		last := map[string]*node{}
		for i := range n.members {
			last[n.members[i].key] = n.members[i].value
		}
		keys := make([]string, 0, len(last))
		for k := range last {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			b.Write(hujson.String(k))
			b.WriteByte(':')
			writeMeaning(b, last[k])
		}
		b.WriteByte('}')
	case n.kind == kindList:
		b.WriteByte('[')
		for i := range n.members {
			if i > 0 {
				b.WriteByte(',')
			}
			writeMeaning(b, n.members[i].value)
		}
		b.WriteByte(']')
	case n.kind == kindString:
		b.Write(hujson.String(n.text))
	case n.kind == kindNumber:
		b.WriteString(number(n.text))
	default:
		b.WriteString(n.text)
	}
}

// number writes a number in only one way: digits without zeros around them,
// and a power of ten. It never rounds, so different numbers stay different.
func number(s string) string {
	mantissa, exponent, hasExponent := strings.Cut(strings.ToLower(s), "e")
	e := 0
	if hasExponent {
		var err error
		if e, err = strconv.Atoi(exponent); err != nil || e > 1<<30 || e < -1<<30 {
			return s
		}
	}
	sign := ""
	if strings.HasPrefix(mantissa, "-") {
		sign, mantissa = "-", mantissa[1:]
	}
	whole, fraction, _ := strings.Cut(mantissa, ".")
	digits := whole + fraction
	e -= len(fraction)
	trimmed := strings.TrimRight(digits, "0")
	e += len(digits) - len(trimmed)
	trimmed = strings.TrimLeft(trimmed, "0")
	switch {
	case trimmed == "":
		return "0"
	case e == 0:
		return sign + trimmed
	}
	return sign + trimmed + "e" + strconv.Itoa(e)
}
