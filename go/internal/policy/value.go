package policy

// Values that an edit writes, in the style of the file. The rules are those
// of Android's PolicyValue.kt (c2224f4b).

import (
	"slices"
	"strings"

	"github.com/tailscale/hujson"
)

type valueKind byte

const (
	valueAbsent valueKind = iota // in a field: the field is removed
	valueString
	valueLiteral // a number, true, false or null
	valueList
	valueObject
	valueRaw // source that is copied as it is
)

type value struct {
	kind   valueKind
	text   string
	items  []value
	fields []field
}

type field struct {
	key   string
	value value
}

func str(s string) value { return value{kind: valueString, text: s} }

func strs(list []string) value {
	v := value{kind: valueList}
	for _, s := range list {
		v.items = append(v.items, str(s))
	}
	return v
}

// strsOrAbsent leaves out a field whose list is empty.
func strsOrAbsent(list []string) value {
	if len(list) == 0 {
		return value{}
	}
	return strs(list)
}

func strOrAbsent(s string) value {
	if s == "" {
		return value{}
	}
	return str(s)
}

func object(fields ...field) value {
	v := value{kind: valueObject}
	for _, f := range fields {
		if f.value.kind != valueAbsent {
			v.fields = append(v.fields, f)
		}
	}
	return v
}

func (v value) scalar() bool {
	return v.kind == valueString || v.kind == valueLiteral || (v.kind == valueRaw && !strings.Contains(v.text, "\n"))
}

// onlyStrings returns the items of a list of strings.
func (v value) onlyStrings() ([]string, bool) {
	if v.kind != valueList {
		return nil, false
	}
	out := make([]string, len(v.items))
	for i, item := range v.items {
		if item.kind != valueString {
			return nil, false
		}
		out[i] = item.text
	}
	return out, true
}

// get returns the last field with a name. Without one its kind is
// valueAbsent.
func (v value) get(key string) value {
	for i := len(v.fields) - 1; i >= 0; i-- {
		if v.fields[i].key == key {
			return v.fields[i].value
		}
	}
	return value{}
}

// parseValue reads any JSON or HuJSON value. Its comments are not kept.
func parseValue(source string) (value, error) {
	n, _, issue := parseAny(source)
	if issue != nil {
		return value{}, issue
	}
	return valueOf(n), nil
}

func valueOf(n *node) value {
	switch n.kind {
	case kindString:
		return str(n.text)
	case kindList:
		v := value{kind: valueList}
		for i := range n.members {
			v.items = append(v.items, valueOf(n.members[i].value))
		}
		return v
	case kindObject:
		v := value{kind: valueObject}
		for i := range n.members {
			v.fields = append(v.fields, field{n.members[i].key, valueOf(n.members[i].value)})
		}
		return v
	}
	return value{kind: valueLiteral, text: n.text}
}

// source writes a value on one line.
func (v value) source() string {
	switch v.kind {
	case valueString:
		return quote(v.text)
	case valueList:
		parts := make([]string, len(v.items))
		for i, item := range v.items {
			parts[i] = item.source()
		}
		return "[" + strings.Join(parts, ",") + "]"
	case valueObject:
		parts := make([]string, len(v.fields))
		for i, f := range v.fields {
			parts[i] = quote(f.key) + ":" + f.value.source()
		}
		return "{" + strings.Join(parts, ",") + "}"
	case valueAbsent:
		return "null"
	}
	return v.text
}

func quote(s string) string { return string(hujson.String(s)) }

// style is how the file is laid out. It is read from the file, so that new
// parts look like the old ones.
type style struct {
	indent         string // one level
	trailingCommas bool   // after the last member of a list over several lines
	align          bool   // the values of fields start in one column
	separator      string // after the commas of a list on one line
	blankSections  bool   // blank lines between sections
	width, tab     int
}

var defaultStyle = style{indent: "\t", trailingCommas: true, align: true, separator: " ", blankSections: true, width: 100, tab: 4}

func (f *File) style() style {
	st := defaultStyle
	found := false
	var trailingYes, trailingNo, alignYes, alignNo, sepSpace, sepNone int
	var visit func(c *node)
	visit = func(c *node) {
		ms := c.members
		if last := len(ms) - 1; last >= 0 {
			if l := f.linesOf(c, last); l.own {
				if ms[last].comma >= 0 {
					trailingYes++
				} else {
					trailingNo++
				}
				if outer := f.indentAt(c.openAt()); !found && strings.HasPrefix(l.indent, outer) && len(l.indent) > len(outer) {
					st.indent, found = l.indent[len(outer):], true
				}
			} else if last > 0 {
				switch f.text[ms[0].end():ms[1].start()] {
				case "":
					sepNone++
				case " ":
					sepSpace++
				}
			}
		}
		if c.kind == kindObject {
			lengths, columns := map[int]bool{}, map[int]bool{}
			wide, single := false, true
			for i := range ms {
				if !f.oneLine(c, i) {
					continue
				}
				lengths[ms[i].keyEnd-ms[i].keyStart] = true
				columns[f.column(ms[i].value.start, st.tab)] = true
				gap := ms[i].value.start - f.colon(&ms[i]) - 1
				wide = wide || gap > 1
				single = single && gap == 1
			}
			if len(lengths) > 1 {
				if len(columns) == 1 && wide {
					alignYes++
				} else if single {
					alignNo++
				}
			}
		}
		for i := range ms {
			if ms[i].value.container() {
				visit(ms[i].value)
			}
		}
	}
	visit(f.root)
	st.trailingCommas = trailingYes >= trailingNo
	st.align = alignYes >= alignNo
	if sepNone > sepSpace {
		st.separator = ""
	}
	gaps, blank := 0, 0
	for i := 1; i < len(f.root.members); i++ {
		if !f.linesOf(f.root, i).own {
			continue
		}
		gaps++
		if strings.Count(f.text[f.root.members[i-1].end():f.root.members[i].start()], "\n") >= 2 {
			blank++
		}
	}
	st.blankSections = blank*2 >= gaps
	return st
}

func (st style) fits(column int, s string) bool {
	return !strings.Contains(s, "\n") && width(s, st.tab, column)+1 <= st.width
}

// render writes a value. indent is that of the line where it starts, and
// column is where on the line that is. Lists of simple values stay on one line
// if they fit. Objects only do that if inline is set.
func (st style) render(v value, indent string, column int, inline bool) string {
	switch v.kind {
	case valueList:
		return st.list(v, indent, column)
	case valueObject:
		return st.object(v, indent, column, inline)
	}
	return v.source()
}

func (st style) list(v value, indent string, column int) string {
	if len(v.items) == 0 {
		return "[]"
	}
	parts := make([]string, len(v.items))
	// Lists in lists are never tried on one line. Otherwise each level would
	// be written twice, and the work would double with each one.
	if !slices.ContainsFunc(v.items, func(item value) bool { return !item.scalar() }) {
		for i, item := range v.items {
			parts[i] = item.source()
		}
		if one := "[" + strings.Join(parts, ","+st.separator) + "]"; st.fits(column, one) {
			return one
		}
	}
	inner := indent + st.indent
	at := width(inner, st.tab, 0)
	for i, item := range v.items {
		parts[i] = st.render(item, inner, at, false)
	}
	return st.block("[", "]", parts, indent)
}

// block writes members on lines of their own.
func (st style) block(open, end string, parts []string, indent string) string {
	var b strings.Builder
	b.WriteString(open + "\n")
	for i, p := range parts {
		b.WriteString(indent + st.indent + p)
		if i < len(parts)-1 || st.trailingCommas {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(indent + end)
	return b.String()
}

func (st style) object(v value, indent string, column int, inline bool) string {
	if len(v.fields) == 0 {
		return "{}"
	}
	if inline {
		parts := make([]string, len(v.fields))
		for i, f := range v.fields {
			inline = inline && (f.value.scalar() || f.value.kind == valueList)
			parts[i] = quote(f.key) + ": " + st.render(f.value, indent, column, false)
		}
		if one := "{" + strings.Join(parts, ","+st.separator) + "}"; inline && st.fits(column, one) {
			return one
		}
	}
	inner := indent + st.indent
	at := width(inner, st.tab, 0)
	keys, plain := make([]string, len(v.fields)), make([]string, len(v.fields))
	longest := 0
	for i, f := range v.fields {
		keys[i] = quote(f.key) + ":"
		n := width(keys[i], st.tab, 0)
		plain[i] = st.render(f.value, inner, at+n+1, false)
		if !strings.Contains(plain[i], "\n") {
			longest = max(longest, n)
		}
	}
	parts := make([]string, len(v.fields))
	for i, f := range v.fields {
		if st.align && !strings.Contains(plain[i], "\n") {
			pad := strings.Repeat(" ", longest-width(keys[i], st.tab, 0)+1)
			parts[i] = keys[i] + pad + st.render(f.value, inner, at+longest+1, false)
		} else {
			parts[i] = keys[i] + " " + plain[i]
		}
	}
	return st.block("{", "}", parts, indent)
}

// field writes a field into an object whose values start at the column align,
// or -1.
func (st style) field(key string, v value, indent string, column, align int) string {
	k := quote(key) + ":"
	end := width(k, st.tab, column)
	pad := " "
	if align > end {
		pad = strings.Repeat(" ", align-end)
	}
	out := st.render(v, indent, end+len(pad), false)
	if strings.Contains(out, "\n") {
		return k + " " + st.render(v, indent, end+1, false)
	}
	return k + pad + out
}
