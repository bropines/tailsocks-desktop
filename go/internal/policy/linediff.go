package policy

// Differences by line, as in Android's LineDiff.kt (c2224f4b): Myers'
// algorithm on what is left without the same lines at the start and the end.

import (
	"cmp"
	"slices"
	"strings"
)

// LineKind says what happened to a line.
type LineKind string

const (
	LineEqual   LineKind = "equal"
	LineRemoved LineKind = "removed"
	LineAdded   LineKind = "added"
	// Only in LineDiff.Rows: Skipped lines that did not change.
	LineSkipped LineKind = "skipped"
)

// Line is a row of a difference. Old and New are the line numbers, from 1, or
// 0 where the line does not exist.
type Line struct {
	Kind    LineKind `json:"kind"`
	Old     int      `json:"old,omitempty"`
	New     int      `json:"new,omitempty"`
	Text    string   `json:"text,omitempty"`
	Skipped int      `json:"skipped,omitempty"`
}

// LineDiff shows the changed lines with three lines around them.
type LineDiff struct {
	Rows    []Line `json:"rows"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// maxLineEdits is how far the search for the shortest difference goes. Beyond
// that, all of the changed middle is shown as removed and added.
const maxLineEdits = 1000

// DiffLines compares two texts by line. They do not have to be policies.
//
//	d := policy.DiffLines(before, after)
//	fmt.Printf("+%d -%d\n", d.Added, d.Removed)
func DiffLines(before, after string) LineDiff {
	edits := diffLines(splitLines(before), splitLines(after))
	d := LineDiff{Rows: foldLines(edits, 3)}
	for _, e := range edits {
		switch e.Kind {
		case LineAdded:
			d.Added++
		case LineRemoved:
			d.Removed++
		}
	}
	return d
}

func splitLines(text string) []string {
	return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}

func diffLines(before, after []string) []Line {
	head := 0
	for head < min(len(before), len(after)) && before[head] == after[head] {
		head++
	}
	tail := 0
	for tail < min(len(before), len(after))-head && before[len(before)-1-tail] == after[len(after)-1-tail] {
		tail++
	}
	out := make([]Line, 0, max(len(before), len(after))+8)
	for i := range head {
		out = append(out, Line{Kind: LineEqual, Old: i + 1, New: i + 1, Text: before[i]})
	}
	a, b := before[head:len(before)-tail], after[head:len(after)-tail]
	kinds, ok := shortestEdits(a, b)
	if !ok {
		kinds = append(slices.Repeat([]LineKind{LineRemoved}, len(a)), slices.Repeat([]LineKind{LineAdded}, len(b))...)
	}
	i, j := head, head
	for _, k := range kinds {
		switch k {
		case LineEqual:
			out = append(out, Line{Kind: k, Old: i + 1, New: j + 1, Text: before[i]})
			i, j = i+1, j+1
		case LineRemoved:
			out = append(out, Line{Kind: k, Old: i + 1, Text: before[i]})
			i++
		default:
			out = append(out, Line{Kind: k, New: j + 1, Text: after[j]})
			j++
		}
	}
	for ; i < len(before); i, j = i+1, j+1 {
		out = append(out, Line{Kind: LineEqual, Old: i + 1, New: j + 1, Text: before[i]})
	}
	return out
}

// shortestEdits returns how a becomes b, unless that takes too many edits.
func shortestEdits(a, b []string) ([]LineKind, bool) {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return nil, true
	}
	limit := min(n+m, maxLineEdits)
	// far[k+limit+1] is how far into a the diagonal k (x-y) got.
	far := make([]int, 2*limit+3)
	at := func(k int) int { return k + limit + 1 }
	var trace [][]int
	found := -1
search:
	for d := 0; d <= limit; d++ {
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && far[at(k-1)] < far[at(k+1)]) {
				x = far[at(k+1)]
			} else {
				x = far[at(k-1)] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x, y = x+1, y+1
			}
			far[at(k)] = x
			if x >= n && y >= m {
				found = d
				break search
			}
		}
		// What the next round starts from: the diagonals from -d to d.
		trace = append(trace, slices.Clone(far[at(-d):at(d)+1]))
	}
	if found < 0 {
		return nil, false
	}
	// Back from the end.
	var out []LineKind
	x, y := n, m
	for d := found; d > 0; d-- {
		// trace[d-1] holds -(d-1) to d-1. Like far, it is 0 beyond that.
		prev := func(k int) int {
			if i := k + d - 1; i >= 0 && i < len(trace[d-1]) {
				return trace[d-1][i]
			}
			return 0
		}
		k := x - y
		prevK := k - 1
		if k == -d || (k != d && prev(k-1) < prev(k+1)) {
			prevK = k + 1
		}
		prevX := prev(prevK)
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			out = append(out, LineEqual)
			x, y = x-1, y-1
		}
		if x == prevX {
			out = append(out, LineAdded)
		} else {
			out = append(out, LineRemoved)
		}
		x, y = prevX, prevY
	}
	for ; x > 0 && y > 0; x, y = x-1, y-1 {
		out = append(out, LineEqual)
	}
	slices.Reverse(out)
	return out, true
}

// foldLines keeps the changes and some lines around them.
func foldLines(edits []Line, around int) []Line {
	keep := make([]bool, len(edits))
	for i, e := range edits {
		if e.Kind != LineEqual {
			for k := max(0, i-around); k <= min(len(edits)-1, i+around); k++ {
				keep[k] = true
			}
		}
	}
	var out []Line
	for i := 0; i < len(edits); {
		if keep[i] {
			out = append(out, edits[i])
			i++
			continue
		}
		start := i
		for i < len(edits) && !keep[i] {
			i++
		}
		out = append(out, Line{Kind: LineSkipped, Skipped: i - start})
	}
	return out
}

// LineRange is a range of lines of the base version, from 1, with both ends.
type LineRange struct {
	First int `json:"first"`
	Last  int `json:"last"`
}

type hunk struct {
	start, end int // lines of the base, from 0
	lines      []string
}

func hunks(base, other []string) []hunk {
	var out []hunk
	at, open := 0, false
	for _, e := range diffLines(base, other) {
		if e.Kind == LineEqual {
			at, open = at+1, false
			continue
		}
		if !open {
			out, open = append(out, hunk{start: at, end: at}), true
		}
		last := &out[len(out)-1]
		if e.Kind == LineRemoved {
			at++
			last.end = at
		} else {
			last.lines = append(last.lines, e.Text)
		}
	}
	return out
}

// Merge puts together two texts that were both edited from base, for when
// somebody else saved first. Changes that touch are conflicts, as in git,
// unless both made the same one. With conflicts there is no text. The merged
// text has \r\n only if mine does, and it must be checked like any other edit.
//
//	merged, conflicts := policy.Merge(base, mine, server)
//	if len(conflicts) == 0 { d = d.Replace(merged) }
func Merge(base, mine, theirs string) (string, []LineRange) {
	lines := splitLines(base)
	a, b := hunks(lines, splitLines(mine)), hunks(lines, splitLines(theirs))
	all := slices.Clone(a)
	var conflicts []LineRange
	for _, hb := range b {
		var touching []hunk
		for _, ha := range a {
			if ha.start <= hb.end && hb.start <= ha.end {
				touching = append(touching, ha)
			}
		}
		switch {
		case len(touching) == 0:
			all = append(all, hb)
		case len(touching) == 1 && touching[0].start == hb.start && touching[0].end == hb.end && slices.Equal(touching[0].lines, hb.lines):
		default:
			for _, ha := range touching {
				first := min(ha.start, hb.start) + 1
				r := LineRange{first, max(first, ha.end, hb.end)}
				if !slices.Contains(conflicts, r) {
					conflicts = append(conflicts, r)
				}
			}
		}
	}
	if len(conflicts) > 0 {
		slices.SortFunc(conflicts, func(x, y LineRange) int { return cmp.Compare(x.First, y.First) })
		return "", conflicts
	}
	slices.SortStableFunc(all, func(x, y hunk) int {
		return cmp.Or(cmp.Compare(x.start, y.start), cmp.Compare(x.end, y.end))
	})
	var out []string
	at := 0
	for _, h := range all {
		out = append(out, lines[at:h.start]...)
		out = append(out, h.lines...)
		at = h.end
	}
	out = append(out, lines[at:]...)
	newline := "\n"
	if strings.Contains(mine, "\r\n") {
		newline = "\r\n"
	}
	return strings.Join(out, newline), nil
}
