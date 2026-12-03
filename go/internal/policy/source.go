package policy

// The smallest edits of a text: each one replaces, adds or removes only the
// bytes of what it is about. The rules are those of Android's SourceEdits.kt
// (c2224f4b). It differs where a comment would be lost: between a value and
// its comma, or next to members that share lines.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// EditCode says why an edit was refused. Nothing was changed then.
type EditCode string

const (
	EditUnparsable EditCode = "unparsable"  // first correct the text
	EditNotFound   EditCode = "not_found"   // what the edit is about
	EditWrongType  EditCode = "wrong_type"  // the file has another kind of value there
	EditTaken      EditCode = "taken"       // the new name
	EditSharedLine EditCode = "shared_line" // a comment needs a line of its own
	EditAmbiguous  EditCode = "ambiguous"   // a section or field is there twice, or in another spelling
	EditInvalid    EditCode = "invalid"     // the edit itself
	EditFailed     EditCode = "failed"      // a bug: the result would not be a policy
)

// EditError is why an edit was refused. Detail is for logs.
type EditError struct {
	Code   EditCode `json:"code"`
	Detail string   `json:"detail,omitempty"`
}

func (e *EditError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Detail) }

func refuse(code EditCode, format string, args ...any) error {
	return &EditError{Code: code, Detail: clip(fmt.Sprintf(format, args...), maxText)}
}

// fieldOrder is where new fields of a rule go, and sectionOrder is where new
// sections go.
var fieldOrder = []string{
	"action", "src", "srcPosture", "proto", "dst", "ip", "app", "via", "users", "checkPeriod", "acceptEnv",
	"recorder", "enforceRecorder", "target", "attr", "accept", "check", "deny",
}

var sectionOrder = []string{
	"groups", "hosts", "ipsets", "postures", "defaultSrcPosture", "tagOwners", "autoApprovers",
	"acls", "grants", "ssh", "nodeAttrs", "tests", "sshTests",
	"derpMap", "randomizeClientPort", "disableIPv4", "OneCGNATRoute",
}

// A change replaces the bytes from start to end.
type change struct {
	start, end int
	text       string
}

func applyChanges(text string, changes []change) (string, error) {
	slices.SortStableFunc(changes, func(a, b change) int {
		return cmp.Or(cmp.Compare(a.start, b.start), cmp.Compare(a.end, b.end))
	})
	var b strings.Builder
	at := 0
	for _, c := range changes {
		if c.start < at || c.end < c.start || c.end > len(text) {
			return "", refuse(EditFailed, "changes overlap at byte %d", c.start)
		}
		b.WriteString(text[at:c.start])
		b.WriteString(c.text)
		at = c.end
	}
	b.WriteString(text[at:])
	return b.String(), nil
}

// readForEdit parses a text. Every edit does that again, so none depends on
// what another one left behind.
func readForEdit(text string) (*File, error) {
	f, issue := parse(text)
	if issue != nil {
		return nil, refuse(EditUnparsable, "%v", issue)
	}
	return f, nil
}

// finish never returns a text that is not a policy.
func (f *File) finish(changes []change) (string, error) {
	out, err := applyChanges(f.text, changes)
	if err != nil {
		return "", err
	}
	if _, issue := parse(out); issue != nil {
		code := EditFailed
		switch issue.Kind {
		case IssueTooLarge, IssueTooDeep, IssueTooManyValues:
			code = EditInvalid
		}
		return "", refuse(code, "the result is not a policy: %v", issue)
	}
	return out, nil
}

// keepLineEndings lets an edit work on \n, and keeps the file's own line
// endings outside of what it changed. Android changes all of them in a file
// that has both kinds.
func keepLineEndings(text string, edit func(string) (string, error)) (string, error) {
	windows := strings.Count(text, "\r\n")
	if windows == 0 {
		return edit(text)
	}
	before := strings.ReplaceAll(text, "\r\n", "\n")
	after, err := edit(before)
	if err != nil || after == before {
		return text, err
	}
	start := 0
	for start < min(len(before), len(after)) && before[start] == after[start] {
		start++
	}
	tail := 0
	for tail < min(len(before), len(after))-start && before[len(before)-1-tail] == after[len(after)-1-tail] {
		tail++
	}
	middle := after[start : len(after)-tail]
	if windows*2 >= strings.Count(before, "\n") {
		middle = strings.ReplaceAll(middle, "\n", "\r\n")
	}
	return text[:windowsOffset(text, start)] + middle + text[windowsOffset(text, len(before)-tail):], nil
}

// windowsOffset finds byte n of the text in which each \r\n is one byte.
func windowsOffset(text string, n int) int {
	i := 0
	for ; n > 0 && i < len(text); n-- {
		if strings.HasPrefix(text[i:], "\r\n") {
			i++
		}
		i++
	}
	return i
}

// setValue replaces a value. setStrings is better for lists, because it keeps
// the comments of their items.
func setValue(text string, p Path, v value) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	old := f.at(p)
	if old == nil || p == "" {
		return "", refuse(EditNotFound, "nothing at %s", p)
	}
	st := f.style()
	out := st.render(v, f.indentAt(old.start), f.column(old.start, st.tab), false)
	if out == text[old.start:old.end] {
		return text, nil
	}
	return f.finish([]change{{old.start, old.end, out}})
}

// A newMember is a value that is written in the file's style or, for a move,
// a member's own text.
type newMember struct {
	key    string // "" in a list
	value  value
	moved  string
	inList bool
}

// insertItem makes a value item index of a list. If there is a heading at that
// place, it goes above the heading, or below it if under is set.
func insertItem(text string, list Path, index int, v value, under bool, note string) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	c := f.at(list)
	switch {
	case c == nil:
		return "", refuse(EditNotFound, "nothing at %s", list)
	case c.kind != kindList:
		return "", refuse(EditWrongType, "%s is not a list", list)
	case index < 0 || index > len(c.members):
		return "", refuse(EditNotFound, "%s has no place %d", list, index)
	}
	return f.finish(f.insert(c, index, newMember{value: v, inList: true}, under, noteLines(note), ""))
}

func appendItem(text string, list Path, v value, note string) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	c := f.at(list)
	if c == nil || c.kind != kindList {
		return "", refuse(EditWrongType, "%s is not a list", list)
	}
	return insertItem(text, list, len(c.members), v, false, note)
}

// putField replaces a field, or adds it at its place in the order. Without
// such a place it goes last.
func putField(text string, in Path, key string, v value, order []string) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	c := f.at(in)
	if c == nil {
		return "", refuse(EditNotFound, "nothing at %s", in)
	}
	if c.kind != kindObject {
		return "", refuse(EditWrongType, "%s is not an object", in)
	}
	if c.field(key) != nil {
		return setValue(text, in.join(key), v)
	}
	index := len(c.members)
	if rank := slices.Index(order, key); rank >= 0 {
		before, after := -1, -1
		for i := range c.members {
			switch r := slices.Index(order, c.members[i].key); {
			case r >= 0 && r < rank:
				before = i
			case r > rank && after < 0:
				after = i
			}
		}
		if before >= 0 {
			index = before + 1
		} else if after >= 0 {
			index = after
		}
	}
	return f.finish(f.insert(c, index, newMember{key: key, value: v}, false, nil, ""))
}

// ensureSection adds an empty section if the file does not have it.
func ensureSection(text string, s Section, empty value) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	if f.root.field(string(s)) != nil {
		return text, nil
	}
	return putField(text, "", string(s), empty, sectionOrder)
}

// noteLines makes a text into // comments. hujson refuses the line separators
// U+2028 and U+2029 in them.
func noteLines(note string) []string {
	if isBlank(note) {
		return nil
	}
	const newline = "\n"
	note = strings.NewReplacer("\r\n", newline, "\r", newline,
		string(rune(lineSeparator)), newline, string(rune(paragraphSeparator)), newline).Replace(note)
	lines := strings.Split(strings.ToValidUTF8(note, string(utf8.RuneError)), newline)
	for i, l := range lines {
		lines[i] = strings.TrimRight("// "+strings.TrimSpace(l), " ")
	}
	return lines
}

// insert returns the changes that add a member. The note's lines go above it,
// and trailing goes after its comma.
func (f *File) insert(c *node, index int, m newMember, under bool, note []string, trailing string) []change {
	st, ms := f.style(), c.members
	isRoot := c == f.root
	body := func(indent string, column int, inline bool) string {
		switch {
		case m.moved != "":
			return m.moved
		case m.inList:
			return st.render(m.value, indent, column, inline)
		}
		return st.field(m.key, m.value, indent, column, f.alignColumn(c, st))
	}
	notes := func(indent string) string {
		var b strings.Builder
		for _, l := range note {
			b.WriteString(indent + l + "\n")
		}
		return b.String()
	}
	tail := "\n"
	if trailing != "" {
		tail = " " + trailing + "\n"
	}

	if len(ms) == 0 {
		outer := f.indentAt(c.openAt())
		inner := outer + st.indent
		blank := isBlank(f.text[c.openAt()+1 : c.closeAt()])
		if c.kind == kindList && m.moved == "" && m.value.scalar() && blank && len(note) == 0 && trailing == "" {
			return []change{{c.openAt() + 1, c.closeAt(), body(outer, f.column(c.openAt()+1, st.tab), false)}}
		}
		comma := ""
		if st.trailingCommas {
			comma = ","
		}
		lines := notes(inner) + inner + body(inner, width(inner, st.tab, 0), false) + comma + tail
		closeLine := f.lineStart(c.closeAt())
		switch {
		case blank:
			return []change{{c.openAt() + 1, c.closeAt(), "\n" + lines + outer}}
		case closeLine > c.openAt() && isBlank(f.text[closeLine:c.closeAt()]):
			return []change{{closeLine, closeLine, lines}}
		}
		return []change{{c.closeAt(), c.closeAt(), "\n" + lines + outer}}
	}

	afterPrevious := index > 0 && (!under || index == len(ms))
	ref := index
	if afterPrevious {
		ref = index - 1
	}
	if l := f.linesOf(c, ref); l.own {
		// A file with rules of one line each gets another one.
		inline := !slices.ContainsFunc(ms, func(m member) bool {
			return m.value.kind != kindObject || strings.Contains(f.text[m.value.start:m.value.end], "\n")
		})
		line := l.indent + body(l.indent, width(l.indent, st.tab, 0), inline)
		gap := ""
		if isRoot && st.blankSections {
			gap = "\n"
		}
		switch {
		case afterPrevious:
			comma := ","
			if index == len(ms) && ms[ref].comma < 0 {
				comma = ""
			}
			out := []change{{l.end, l.end, gap + notes(l.indent) + line + comma + tail}}
			if ms[ref].comma < 0 {
				end := ms[ref].value.end
				out = append(out, change{end, end, ","})
			}
			return out
		}
		at := l.start
		if cm := f.commentsOf(c, index); index == 0 && !under {
			at = f.lineBreak(c.openAt()) + 1 // Above a comment that opens the container.
		} else if cm.noteStart >= 0 {
			at = cm.noteStart
		}
		lines := notes(l.indent) + line + "," + tail + gap
		if hasCommentAcross(f, c, index, at) {
			// This is inside a block comment, where the new member would not
			// count. The space right before the member never is.
			at = ms[index].start()
			lines = strings.TrimPrefix(lines, l.indent) + l.indent
		}
		return []change{{at, at, lines}}
	}

	// Members that share lines are separated like the first two. Comments
	// cannot have their own lines here, so they become one block comment.
	sep := st.separator
	if len(ms) >= 2 {
		if gap := f.text[ms[0].end():ms[1].start()]; isBlank(gap) && !strings.Contains(gap, "\n") {
			sep = gap
		}
	}
	words := make([]string, 0, len(note)+1)
	for _, l := range note {
		words = append(words, commentText(l))
	}
	if trailing != "" {
		words = append(words, commentText(trailing))
	}
	lead := ""
	if len(words) > 0 {
		lead = "/* " + strings.ReplaceAll(strings.Join(words, " "), "*/", "* /") + " */ "
	}
	if index < len(ms) {
		at := ms[index].start()
		return []change{{at, at, lead + body(f.indentAt(at), f.column(at, st.tab), true) + "," + sep}}
	}
	last := &ms[len(ms)-1]
	at := last.end()
	if last.comma >= 0 {
		return []change{{at, at, sep + lead + body(f.indentAt(at), f.column(at, st.tab)+len(sep), true) + ","}}
	}
	return []change{{at, at, "," + sep + lead + body(f.indentAt(at), f.column(at, st.tab)+1+len(sep), true)}}
}

// alignColumn is the column that the values of an object's fields share, or
// -1. One field alone does not show that there is one.
func (f *File) alignColumn(c *node, st style) int {
	if !st.align || c.kind != kindObject {
		return -1
	}
	found, n := -1, 0
	for i := range c.members {
		if !f.oneLine(c, i) {
			continue
		}
		column := f.column(c.members[i].value.start, st.tab)
		if n > 0 && column != found {
			return -1
		}
		found = column
		n++
	}
	if n < 2 {
		return -1
	}
	return found
}

// removeAt removes a member, its comma, and the comment after it. With
// withNote its note goes too. A heading above it always stays.
func removeAt(text string, p Path, withNote bool) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	c, i := f.memberAt(p)
	if c == nil {
		return "", refuse(EditNotFound, "nothing at %s", p)
	}
	return f.finish(f.remove(c, i, withNote))
}

func (f *File) remove(c *node, i int, withNote bool) []change {
	text, ms := f.text, c.members
	m := &ms[i]
	inside := c.openAt() + 1
	if l := f.linesOf(c, i); l.own {
		from, to := l.start, l.end
		if cm := f.commentsOf(c, i); withNote && cm.noteStart >= 0 {
			from = cm.noteStart
		}
		// A block comment may end on the member's own line. It stays.
		for _, p := range pieces(text, c.gapStart(i), m.start()) {
			if p.comment && p.start < from && from < p.end {
				from = p.end
			}
		}
		if len(ms) == 1 && !hasComment(text, inside, from) && !hasComment(text, to, c.closeAt()) {
			return []change{{inside, c.closeAt(), ""}}
		}
		var out []change
		if i > 0 && i == len(ms)-1 && m.comma < 0 {
			out = append(out, change{ms[i-1].comma, ms[i-1].comma + 1, ""})
		}
		// Leave no two blank lines, and none next to a bracket.
		if from == f.lineStart(from) {
			first := f.lineBreak(c.openAt()) + 1
			open := from == first
			blank := from > first && f.blankLine(from-1)
			switch {
			case (open || blank) && f.blankLine(to) && f.lineBreak(to) < c.closeAt():
				to = f.lineBreak(to) + 1
			case blank && to <= c.closeAt() && isBlank(text[to:c.closeAt()]):
				from = f.lineStart(from - 1)
			}
		}
		return append(out, change{from, to, ""})
	}
	switch {
	case len(ms) == 1:
		if hasComment(text, inside, m.start()) || hasComment(text, m.value.end, c.closeAt()) {
			return []change{{m.start(), m.end(), ""}}
		}
		return []change{{inside, c.closeAt(), ""}}
	case i < len(ms)-1:
		to := m.end()
		for to < ms[i+1].start() && isSpace(text[to]) {
			to++
		}
		if to < ms[i+1].start() {
			to = m.end() // A comment about the next member stays as it is.
		}
		return []change{{m.start(), to, ""}}
	}
	prev := &ms[i-1]
	switch {
	case hasComment(text, prev.end(), m.start()) || hasComment(text, prev.value.end, prev.end()):
		out := []change{{m.start(), m.end(), ""}}
		if m.comma < 0 {
			out = append(out, change{prev.comma, prev.comma + 1, ""})
		}
		return out
	case m.comma >= 0:
		return []change{{prev.end(), m.end(), ""}}
	}
	return []change{{prev.value.end, m.end(), ""}}
}

// moveItem makes member from of a container member to, with its own text and
// comments. under says on which side of a heading it lands. With from == to it
// only passes a heading: its own, or with under the next member's.
func moveItem(text string, in Path, from, to int, under bool) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	c := f.at(in)
	if !c.container() {
		return "", refuse(EditWrongType, "%s is not a list or an object", in)
	}
	ms := c.members
	if from < 0 || to < 0 || from >= len(ms) || to >= len(ms) {
		return "", refuse(EditNotFound, "cannot move %d to %d of %d", from, to, len(ms))
	}
	m := &ms[from]
	cm, l := f.commentsOf(c, from), f.linesOf(c, from)
	crosses := cm.header != ""
	if under {
		crosses = from < len(ms)-1 && f.commentsOf(c, from+1).header != ""
	}
	if from == to && (len(ms) == 1 || !l.own || !crosses) {
		return text, nil
	}
	start := m.start()
	var note []string
	trailing := ""
	if l.own {
		start = l.start + len(l.indent)
		// A block comment that starts above this line is part of the note.
		for _, p := range pieces(text, c.gapStart(from), m.start()) {
			if p.comment && p.start < start && start < p.end {
				start = p.end
			}
		}
		if cm.noteStart >= 0 && cm.noteStart < l.start {
			if hasCommentAcross(f, c, from, l.start) || hasCommentAcross(f, c, from, cm.noteStart) {
				note = noteLines(cm.note)
			} else {
				for _, line := range strings.Split(strings.TrimSuffix(text[cm.noteStart:l.start], "\n"), "\n") {
					note = append(note, strings.TrimPrefix(line, l.indent))
				}
			}
		}
		trailing = cm.trailingRaw
	}
	end := m.value.end
	if m.comma >= 0 && hasComment(text, end, m.comma) {
		end = m.comma
	}
	removed, err := f.finish(f.remove(c, from, true))
	if err != nil {
		return "", err
	}
	g, err := readForEdit(removed)
	if err != nil {
		return "", err
	}
	target := g.at(in)
	return g.finish(g.insert(target, to, newMember{moved: text[start:end], inList: target.kind == kindList}, under, note, trailing))
}

// hasCommentAcross tells if a comment before a member includes an offset.
func hasCommentAcross(f *File, c *node, i, at int) bool {
	return slices.ContainsFunc(pieces(f.text, c.gapStart(i), c.members[i].start()), func(p piece) bool {
		return p.comment && p.start < at && at < p.end
	})
}

// renameKey changes the key of a field. It keeps the column of its value.
func renameKey(text string, p Path, key string) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	c, i := f.memberAt(p)
	switch {
	case c == nil:
		return "", refuse(EditNotFound, "nothing at %s", p)
	case c.kind != kindObject:
		return "", refuse(EditWrongType, "%s is not a field", p)
	case c.members[i].key == key:
		return text, nil
	case c.field(key) != nil:
		return "", refuse(EditTaken, "%s", key)
	}
	return f.finish(f.renameChanges(&c.members[i], key))
}

func (f *File) renameChanges(m *member, key string) []change {
	quoted := quote(key)
	out := []change{{m.keyStart, m.keyEnd, quoted}}
	colon := f.colon(m)
	between := f.text[colon+1 : m.value.start]
	if len(between) > 1 && strings.Trim(between, " ") == "" {
		longer := width(quoted, 1, 0) - width(f.text[m.keyStart:m.keyEnd], 1, 0)
		out = append(out, change{colon + 1, m.value.start, strings.Repeat(" ", max(1, len(between)-longer))})
	}
	return out
}

// setComment replaces the comment directly above a member, also if it is a
// heading. Without a text it removes it.
func setComment(text string, p Path, comment string) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	c, i := f.memberAt(p)
	if c == nil {
		return "", refuse(EditNotFound, "nothing at %s", p)
	}
	l := f.linesOf(c, i)
	if !l.own || hasCommentAcross(f, c, i, l.start) {
		return "", refuse(EditSharedLine, "%s does not have its own lines", p)
	}
	from := l.start
	if cm := f.commentsOf(c, i); cm.blockStart >= 0 {
		from = cm.blockStart
	}
	if hasCommentAcross(f, c, i, from) {
		return "", refuse(EditSharedLine, "%s shares a line with another comment", p)
	}
	var b strings.Builder
	for _, line := range noteLines(comment) {
		b.WriteString(l.indent + line + "\n")
	}
	if text[from:l.start] == b.String() {
		return text, nil
	}
	return f.finish([]change{{from, l.start, b.String()}})
}

// maxListChanges limits how many items of a list one edit adds and removes,
// because each is an edit of its own.
const maxListChanges = 1000

// setStrings makes a list hold exactly these items. Items that stay keep
// their lines and comments. A missing field is added. A list on one line that
// gets too long is written with one item per line, unless it has comments.
func setStrings(text string, p Path, items, order []string) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	list := f.at(p)
	if list == nil {
		parent, key, ok := p.split()
		if !ok {
			return "", refuse(EditNotFound, "nothing at %s", p)
		}
		return putField(text, parent, key, strs(items), order)
	}
	if list.kind != kindList {
		return setValue(text, p, strs(items))
	}
	oldKept, newKept := commonItems(list, items)
	kept := 0
	for _, k := range oldKept {
		if k {
			kept++
		}
	}
	if len(oldKept)+len(newKept)-2*kept > maxListChanges {
		return "", refuse(EditInvalid, "more than %d items of %s would change", maxListChanges, p)
	}
	// From the end, so that the indexes before it stay right.
	for i := len(oldKept) - 1; i >= 0; i-- {
		if !oldKept[i] {
			if text, err = removeAt(text, p.index(i), true); err != nil {
				return "", err
			}
		}
	}
	for i, item := range items {
		if !newKept[i] {
			if text, err = insertItem(text, p, i, str(item), false, ""); err != nil {
				return "", err
			}
		}
	}
	return reflow(text, p)
}

// commonItems says which items stay: the same ones at the start and the end,
// and a longest common subsequence of the rest. If that would be too much
// work, none of the rest stays.
func commonItems(list *node, items []string) (oldKept, newKept []bool) {
	n, m := len(list.members), len(items)
	oldKept, newKept = make([]bool, n), make([]bool, m)
	same := func(i, j int) bool {
		v := list.members[i].value
		return v.kind == kindString && v.text == items[j]
	}
	head := 0
	for head < min(n, m) && same(head, head) {
		oldKept[head], newKept[head] = true, true
		head++
	}
	for n > head && m > head && same(n-1, m-1) {
		n, m = n-1, m-1
		oldKept[n], newKept[m] = true, true
	}
	rows, columns := n-head, m-head
	if rows*columns > 4_000_000 {
		return oldKept, newKept
	}
	best := make([][]int32, rows+1)
	for i := range best {
		best[i] = make([]int32, columns+1)
	}
	for i := rows - 1; i >= 0; i-- {
		for j := columns - 1; j >= 0; j-- {
			if same(head+i, head+j) {
				best[i][j] = best[i+1][j+1] + 1
			} else {
				best[i][j] = max(best[i+1][j], best[i][j+1])
			}
		}
	}
	for i, j := 0, 0; i < rows && j < columns; {
		switch {
		case same(head+i, head+j):
			oldKept[head+i], newKept[head+j] = true, true
			i, j = i+1, j+1
		case best[i+1][j] >= best[i][j+1]:
			i++
		default:
			j++
		}
	}
	return oldKept, newKept
}

func reflow(text string, p Path) (string, error) {
	f, err := readForEdit(text)
	if err != nil {
		return "", err
	}
	list := f.at(p)
	if list == nil || list.kind != kindList || len(list.members) == 0 ||
		strings.Contains(text[list.start:list.end], "\n") || hasComment(text, list.openAt()+1, list.closeAt()) {
		return text, nil
	}
	st := f.style()
	if width(text[f.lineStart(list.start):f.lineBreak(list.end)], st.tab, 0) <= st.width {
		return text, nil
	}
	parts := make([]string, len(list.members))
	for i := range list.members {
		v := list.members[i].value
		parts[i] = text[v.start:v.end]
	}
	return f.finish([]change{{list.start, list.end, st.block("[", "]", parts, f.indentAt(list.start))}})
}
