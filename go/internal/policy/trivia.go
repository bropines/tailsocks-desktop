package policy

// Comments and lines around the members of an object or list. The rules are
// those of Android's Trivia.kt (c2224f4b).

import "strings"

// A piece is either whitespace or one comment. A // comment ends before its
// newline.
type piece struct {
	comment    bool
	start, end int
}

// pieces splits the whitespace and comments from an offset on. It stops at
// end, and at the first byte that is neither.
func pieces(text string, from, end int) []piece {
	var out []piece
	for i := from; i < end; {
		start := i
		switch {
		case isSpace(text[i]):
			for i < end && isSpace(text[i]) {
				i++
			}
			out = append(out, piece{false, start, i})
		case strings.HasPrefix(text[i:end], "//"):
			if n := strings.IndexByte(text[i:end], '\n'); n >= 0 {
				i += n
			} else {
				i = end
			}
			out = append(out, piece{true, start, i})
		case strings.HasPrefix(text[i:end], "/*"):
			if n := strings.Index(text[i+2:end], "*/"); n >= 0 {
				i += n + 4
			} else {
				i = end
			}
			out = append(out, piece{true, start, i})
		default:
			return out
		}
	}
	return out
}

// hasComment looks between two offsets that are not inside a string or a
// comment. In a valid file only a comment has a slash outside a string.
func hasComment(text string, from, to int) bool {
	for i := from; i < to; {
		switch text[i] {
		case '"':
			end := stringEnd(text, i)
			if end < 0 {
				return false
			}
			i = end
		case '/':
			return true
		default:
			i++
		}
	}
	return false
}

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }

// comments are the comments around one member.
//
// note is written directly above the member, without a blank line on either
// side. It describes the member, and is moved and removed with it. The comment
// above a section of the file is always its note.
//
// header is also directly above the member, but with a blank line over it, or
// it opens a list of several members. It belongs to a run of members and stays
// where it is.
//
// trailing follows the member on its last line.
type comments struct {
	note, header, trailing string
	// trailing as it is written, with its marks.
	trailingRaw string
	// Where the first line of the note, and of the note or header, starts. -1
	// if there is none.
	noteStart, blockStart int
}

// commentText removes the marks of a comment.
func commentText(raw string) string {
	if rest, ok := strings.CutPrefix(raw, "//"); ok {
		return strings.TrimSpace(rest)
	}
	lines := strings.Split(strings.TrimSuffix(strings.TrimPrefix(raw, "/*"), "*/"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "*"))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// gapStart is where the space before a member starts.
func (n *node) gapStart(i int) int {
	if i == 0 {
		return n.openAt() + 1
	}
	return n.members[i-1].end()
}

func (f *File) commentsOf(c *node, i int) comments {
	m := &c.members[i]
	from := c.gapStart(i)
	out := comments{noteStart: -1, blockStart: -1}
	var block []piece
	blank := false
	if n := strings.IndexByte(f.text[from:m.start()], '\n'); n >= 0 {
		firstBreak := from + n
		gap := pieces(f.text, from, m.start())
	walk:
		for k := len(gap) - 1; k >= 0; k-- {
			p := gap[k]
			if p.comment {
				if p.start < firstBreak {
					break // It follows the member before this one.
				}
				block = append(block, p)
				continue
			}
			s := max(p.start, firstBreak)
			if s > p.end {
				break
			}
			switch {
			case strings.Count(f.text[s:p.end], "\n") >= 2:
				blank = true
				break walk
			case p.start <= firstBreak:
				break walk
			}
		}
	}
	if len(block) > 0 {
		var lines []string
		for k := len(block) - 1; k >= 0; k-- {
			lines = append(lines, commentText(f.text[block[k].start:block[k].end]))
		}
		joined := strings.Join(lines, "\n")
		out.blockStart = f.lineStart(block[len(block)-1].start)
		if c != f.root && (blank || (i == 0 && len(c.members) > 1)) {
			out.header = joined
		} else {
			out.note, out.noteStart = joined, out.blockStart
		}
	}
	for _, p := range pieces(f.text, m.end(), len(f.text)) {
		if p.comment {
			out.trailingRaw = f.text[p.start:p.end]
			out.trailing = commentText(out.trailingRaw)
			break
		}
		if strings.IndexByte(f.text[p.start:p.end], '\n') >= 0 {
			break
		}
	}
	return out
}

// memberLines says where a member is in the lines of the file. It has its own
// lines if nothing else shares them, apart from comments and its comma. Such a
// member is added and removed as whole lines, others ("a", "b") by character.
type memberLines struct {
	own bool
	// The start of its first line, and what follows the newline after its last.
	start, end int
	indent     string
}

func (f *File) linesOf(c *node, i int) memberLines {
	m := &c.members[i]
	if strings.IndexByte(f.text[c.gapStart(i):m.start()], '\n') < 0 {
		return memberLines{}
	}
	for _, p := range pieces(f.text, m.end(), len(f.text)) {
		if p.comment {
			continue
		}
		if n := strings.IndexByte(f.text[p.start:p.end], '\n'); n >= 0 {
			return memberLines{own: true, start: f.lineStart(m.start()), end: p.start + n + 1, indent: f.indentAt(m.start())}
		}
	}
	return memberLines{}
}

// oneLine tells if a member has its own lines and its value is on one.
func (f *File) oneLine(c *node, i int) bool {
	v := c.members[i].value
	return f.linesOf(c, i).own && strings.IndexByte(f.text[v.start:v.end], '\n') < 0
}

func (f *File) lineStart(at int) int { return f.lines.offset(f.lines.line(at)) }

// lineBreak is the offset of the newline that ends the line, or the end.
func (f *File) lineBreak(at int) int {
	if n := strings.IndexByte(f.text[at:], '\n'); n >= 0 {
		return at + n
	}
	return len(f.text)
}

func (f *File) blankLine(at int) bool {
	s := f.lineStart(at)
	return isBlank(f.text[s:f.lineBreak(s)])
}

func (f *File) indentAt(at int) string {
	s := f.lineStart(at)
	e := s
	for e < len(f.text) && (f.text[e] == ' ' || f.text[e] == '\t') {
		e++
	}
	return f.text[s:e]
}

// column is where on its line an offset is shown, from 0.
func (f *File) column(at, tab int) int { return width(f.text[f.lineStart(at):at], tab, 0) }

// width is the column after a text that starts at a column.
func width(s string, tab, column int) int {
	for _, r := range s {
		if r == '\t' {
			column += tab - column%tab
		} else {
			column++
		}
	}
	return column
}

// colon is the offset of a field's colon. There may be a comment before it.
func (f *File) colon(m *member) int {
	at := m.keyEnd
	for _, p := range pieces(f.text, m.keyEnd, m.value.start) {
		at = p.end
	}
	return at
}
