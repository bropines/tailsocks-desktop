package policy

import (
	"fmt"
	"strconv"
	"strings"
)

// Path says where a value is, as a JSON Pointer (RFC 6901): "/acls/3/dst" or
// "/autoApprovers/routes/10.0.0.0~18". The whole file is "".
type Path string

// PathOf makes a path out of keys and indexes.
//
//	policy.PathOf("acls", 3, "dst") // "/acls/3/dst"
func PathOf(steps ...any) Path {
	var p Path
	for _, s := range steps {
		p = p.join(fmt.Sprint(s))
	}
	return p
}

func (p Path) join(step string) Path {
	return p + "/" + Path(strings.ReplaceAll(strings.ReplaceAll(step, "~", "~0"), "/", "~1"))
}

func (p Path) index(i int) Path { return p.join(strconv.Itoa(i)) }

func (p Path) steps() ([]string, bool) {
	if p == "" {
		return nil, true
	}
	if p[0] != '/' {
		return nil, false
	}
	out := strings.Split(string(p[1:]), "/")
	for i, s := range out {
		out[i] = strings.ReplaceAll(strings.ReplaceAll(s, "~1", "/"), "~0", "~")
	}
	return out, true
}

// split returns the container's path and the last step. ok is false for the
// whole file and for what is not a path.
func (p Path) split() (parent Path, last string, ok bool) {
	steps, valid := p.steps()
	if !valid || len(steps) == 0 {
		return "", "", false
	}
	return p[:strings.LastIndexByte(string(p), '/')], steps[len(steps)-1], true
}

// at returns the value at a path, or nil.
func (f *File) at(p Path) *node {
	steps, ok := p.steps()
	if !ok {
		return nil
	}
	n := f.root
	for _, s := range steps {
		i := n.child(s)
		if i < 0 {
			return nil
		}
		n = n.members[i].value
	}
	return n
}

// child returns the index of the member that a step names, or -1.
func (n *node) child(step string) int {
	if n == nil {
		return -1
	}
	switch n.kind {
	case kindObject:
		return n.indexOf(step)
	case kindList:
		if i, err := strconv.Atoi(step); err == nil && i >= 0 && i < len(n.members) && strconv.Itoa(i) == step {
			return i
		}
	}
	return -1
}

// memberAt returns the container of what a path names, and its index there.
func (f *File) memberAt(p Path) (*node, int) {
	parent, last, ok := p.split()
	if !ok {
		return nil, -1
	}
	c := f.at(parent)
	i := c.child(last)
	if i < 0 {
		return nil, -1
	}
	return c, i
}

// Line returns the line, from 1, where what a path names starts. It is 0 if
// there is no such thing.
//
//	line := f.Line("/acls/3")
func (f *File) Line(p Path) int {
	if p == "" {
		return f.lines.line(f.root.start)
	}
	c, i := f.memberAt(p)
	if c == nil {
		return 0
	}
	return f.lines.line(c.members[i].start())
}
