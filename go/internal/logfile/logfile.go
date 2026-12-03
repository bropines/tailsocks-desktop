// Package logfile keeps logs small while they are written, and reads them in
// parts.
//
// A log is FILE and, from before its last rotation, FILE.1. Another process,
// a tailscaled that outlives us, has FILE open all the time. So Trim copies it
// to FILE.1 and then makes FILE empty, instead of renaming it: after that the
// process would go on writing to FILE.1 without an end.
//
// This is right because FILE is always opened for appending. On Unix that is
// O_APPEND. On Windows Go then opens it with FILE_APPEND_DATA and without
// FILE_WRITE_DATA, and the system ignores the offset of a write with such a
// handle. An inherited handle keeps both. So the next line always goes to the
// new end, and no hole appears. Windows lets us change the size, because Go
// opens files with FILE_SHARE_WRITE. Lines that are written between the end of
// the copy and the next system call, which empties the file, are lost.
//
// Our tailscaled keeps its log small in the same way, also without a layer. It
// has a lock on FILE as long as it runs (patches/desktop/66). Then Alone, and
// so also Trim, leaves both files to it. An older tailscaled has no lock: its
// log grows while there is no layer. Only the process that holds the
// installation's lock may call Trim and Alone.
package logfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/lock"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/redact"
)

// MaxSize is when a log is rotated.
const MaxSize = 5 << 20

const (
	maxPart = 256 << 10 // bytes of the file in one answer
	maxLine = 16 << 10  // what is shown of a line; the rest is only in the file
	idSize  = 256
)

var (
	mu    sync.RWMutex // keeps Trim away from a running Read
	alone sync.Mutex   // see Alone; after mu
)

// ErrOwned means that the tailscaled that writes the log also does the rest.
var ErrOwned = errors.New("the running tailscaled limits this log and covers passwords in it by itself")

// Alone calls do, which may change FILE in place and FILE.1. Nobody else
// changes them meanwhile, apart from what is added to FILE. It must not be
// called in do.
func Alone(path string, do func() error) error {
	alone.Lock()
	defer alone.Unlock()
	f, err := lock.Log(path)
	switch {
	case errors.Is(err, lock.ErrHeld):
		return ErrOwned
	case err == nil:
		defer f.Close()
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	return do()
}

// Trim rotates the log if it is longer than limit. FILE.1 then has at most
// twice the limit, even if the log has become much longer. It does nothing if
// tailscaled does it.
func Trim(path string, limit int64) error { return TrimThen(path, limit, nil) }

// TrimThen also calls then, if it is not nil, after a rotation. Until it
// returns no Read sees FILE.1.
func TrimThen(path string, limit int64, then func() error) error {
	if fi, err := os.Stat(path); err != nil || fi.Size() <= limit {
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	err := Alone(path, func() error {
		if err := trim(path, limit); err != nil {
			return fmt.Errorf("%s cannot be rotated: %w", path, err)
		}
		if then != nil {
			return then()
		}
		return nil
	})
	if errors.Is(err, ErrOwned) {
		err = nil
	}
	return err
}

func trim(path string, limit int64) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || fi.Size() <= limit { // tailscaled was first, and has ended
		return err
	}
	start := int64(0) // everything, so that a reader finds its place again
	if fi.Size() > 2*limit {
		start = fi.Size() - limit
		// At the beginning of a line. If there is none soon, anywhere.
		b := make([]byte, maxPart)
		n, _ := f.ReadAt(b, start)
		start += int64(bytes.IndexByte(b[:n], '\n') + 1)
	}
	old, err := os.OpenFile(path+".1", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	// A process that writes faster than this copies must not make it endless.
	_, err = io.Copy(old, io.NewSectionReader(f, start, 2*limit))
	if err == nil {
		err = f.Truncate(0)
	}
	if cerr := old.Close(); err == nil {
		err = cerr
	} else {
		// For example the disk is full. A part of the copy would look like
		// older lines, but the log still has them.
		err = errors.Join(err, os.Remove(old.Name()))
	}
	return err
}

// file is one of the two files. Without a whole first line it counts as
// missing, because it has no id.
type file struct {
	f    *os.File
	size int64
	// id comes from the first line, so it is the same before and after a
	// rotation, and another one in a new file. The lines have times.
	id string
}

func open(path string) (file, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return file{}, nil
	}
	if err != nil {
		return file{}, err
	}
	fi, err := f.Stat()
	if err == nil && !fi.Mode().IsRegular() {
		err = fmt.Errorf("%s is not a file", path)
	}
	if err != nil {
		f.Close()
		return file{}, err
	}
	id := firstLine(f)
	if id == "" {
		f.Close()
		return file{}, nil
	}
	return file{f, fi.Size(), id}, nil
}

func firstLine(f *os.File) (id string) {
	b := make([]byte, idSize)
	n, _ := io.ReadFull(io.NewSectionReader(f, 0, idSize), b)
	end := bytes.IndexByte(b[:n], '\n')
	if end < 0 && n < idSize {
		return ""
	}
	if end >= 0 {
		n = end
	}
	sum := sha256.Sum256(b[:n])
	return hex.EncodeToString(sum[:8])
}

// begunAnew says whether tailscaled has emptied the file since it was opened.
func (f file) begunAnew() bool {
	if !f.exists() {
		return false
	}
	fi, err := f.f.Stat()
	return err != nil || fi.Size() < f.size || firstLine(f.f) != f.id
}

// copies says whether f is the beginning of cur, or all of it. FILE.1 is that
// while FILE is copied, and after a crash then.
func (f file) copies(cur file) bool {
	if !f.exists() || !cur.exists() || f.id != cur.id || f.size > cur.size {
		return false
	}
	from := max(0, f.size-idSize)
	a, aerr := f.read(from, f.size)
	b, berr := cur.read(from, f.size)
	return aerr == nil && berr == nil && bytes.Equal(a, b)
}

func (f file) close() {
	if f.f != nil {
		f.f.Close()
	}
}

func (f file) exists() bool                     { return f.f != nil }
func (f file) pos(offset int64) protocol.LogPos { return protocol.LogPos{File: f.id, Offset: offset} }

func (f file) has(p protocol.LogPos) bool {
	return f.exists() && f.id == p.File && p.Offset >= 0 && p.Offset <= f.size
}

func (f file) read(from, to int64) ([]byte, error) {
	b := make([]byte, to-from)
	_, err := f.f.ReadAt(b, from)
	return b, err
}

// Read reads one part of the log. Other files than FILE and FILE.1 are never
// opened, whatever the positions say.
func Read(path string, p protocol.LogsParams, hide *redact.Filter) (r protocol.LogsResult, err error) {
	if p.Before != nil && p.After != nil {
		return r, errors.New("only one of before and after is possible")
	}
	mu.RLock()
	defer mu.RUnlock()
	for range 3 { // mu does not keep a tailscaled away
		var again bool
		if r, again, err = readOnce(path, p, hide); !again {
			break
		}
	}
	if r.Lines == nil {
		r.Lines = []protocol.LogLine{} // never null
	}
	return r, err
}

// readOnce returns again if what it has read may be mixed up.
func readOnce(path string, p protocol.LogsParams, hide *redact.Filter) (r protocol.LogsResult, again bool, err error) {
	cur, err := open(path)
	if err != nil {
		return r, false, err
	}
	defer cur.close()
	old, err := open(path + ".1")
	if err != nil {
		return r, false, err
	}
	defer old.close()
	kept := old
	if old.copies(cur) {
		kept = file{}
	}
	r, err = readFiles(kept, cur, p, hide)
	return r, cur.begunAnew() || old.begunAnew(), err
}

func readFiles(old, cur file, p protocol.LogsParams, hide *redact.Filter) (r protocol.LogsResult, err error) {
	switch {
	case p.Before != nil:
		r, err = before(old, cur, *p.Before, hide)
	case p.After != nil:
		r, err = after(old, cur, *p.After, hide)
	default:
		r, err = newest(old, cur, hide)
	}
	return r, err
}

func newest(old, cur file, hide *redact.Filter) (protocol.LogsResult, error) {
	switch {
	case cur.exists():
		r, err := cur.backward(cur.size, hide)
		r.More = r.More || old.exists()
		return r, err
	case old.exists():
		return old.backward(old.size, hide)
	}
	return protocol.LogsResult{}, nil // both positions are the beginning
}

func before(old, cur file, p protocol.LogPos, hide *redact.Filter) (protocol.LogsResult, error) {
	switch {
	case cur.has(p) && p.Offset > 0:
		r, err := cur.backward(p.Offset, hide)
		r.End, r.Unfinished = p, nil
		r.More = r.More || old.exists()
		return r, err
	case cur.has(p) && old.exists():
		r, err := old.backward(old.size, hide)
		if r.Unfinished != nil { // nobody will finish it
			r.Lines, r.Unfinished = append(r.Lines, *r.Unfinished), nil
		}
		r.End = p
		return r, err
	case old.has(p):
		r, err := old.backward(p.Offset, hide)
		r.End, r.Unfinished = p, nil
		return r, err
	}
	// Either nothing is older, or it is not kept any more.
	return protocol.LogsResult{Start: p, End: p, Gap: p.File != "" && !cur.has(p)}, nil
}

func after(old, cur file, p protocol.LogPos, hide *redact.Filter) (protocol.LogsResult, error) {
	if p.File == "" {
		switch {
		case old.exists():
			p = old.pos(0)
		case cur.exists():
			p = cur.pos(0)
		default:
			return protocol.LogsResult{}, nil
		}
	}
	switch {
	case cur.has(p):
		return cur.forward(p.Offset, hide)
	case old.has(p):
		r, err := old.forward(p.Offset, hide)
		if err != nil || r.More {
			return r, err
		}
		if r.Unfinished != nil { // nobody will finish it
			r.Lines, r.Unfinished = append(r.Lines, *r.Unfinished), nil
		}
		r.End = old.pos(old.size)
		r.More = cur.exists()
		if len(r.Lines) == 0 && cur.exists() {
			start := r.Start
			r, err = cur.forward(0, hide)
			r.Start = start
		}
		return r, err
	}
	r, err := newest(old, cur, hide)
	r.Gap = true
	return r, err
}

// backward reads the part before end. end is the beginning of a line, the end
// of the file, or a place in a line that is too long.
func (f file) backward(end int64, hide *redact.Filter) (r protocol.LogsResult, err error) {
	start := max(0, end-maxPart)
	b, err := f.read(start, end)
	if err != nil {
		return r, err
	}
	if start > 0 {
		// What is before the first end of a line belongs to the next part.
		n := bytes.IndexByte(b, '\n') + 1
		if n == 0 || n == len(b) { // there is no other line
			last, err := f.read(start-1, start)
			if err != nil {
				return r, err
			}
			if last[0] != '\n' {
				// The end of a line that is too long. Its beginning is
				// further up.
				r.Start, r.End, r.More = f.pos(start), f.pos(end), true
				return r, nil
			}
			n = 0
		}
		start, b = start+int64(n), b[n:]
	}
	r.Start, r.End, r.More = f.pos(start), f.pos(end), start > 0
	rest := add(&r, b, hide)
	if len(rest) > 0 && end == f.size {
		l := line(rest, false, hide)
		r.Unfinished = &l
		r.End = f.pos(end - int64(len(rest)))
	} else if len(rest) > 0 {
		// The beginning of a line that is too long. As end may be right after
		// it, look from there on.
		from := end - int64(len(rest))
		if rest, err = f.read(from, min(f.size, from+maxLine+1)); err != nil {
			return r, err
		}
		rest, _, whole := bytes.Cut(rest, []byte("\n"))
		r.Lines = append(r.Lines, line(rest, !whole, hide))
	}
	return r, nil
}

// forward reads the part after start, which is like the end of backward.
func (f file) forward(start int64, hide *redact.Filter) (r protocol.LogsResult, err error) {
	end := min(f.size, start+maxPart)
	b, err := f.read(start, end)
	if err != nil {
		return r, err
	}
	r.Start, r.More = f.pos(start), end < f.size
	inLine := false
	if start > 0 {
		last, err := f.read(start-1, start)
		if err != nil {
			return r, err
		}
		inLine = last[0] != '\n'
	}
	if inLine { // the rest of a line that is too long
		n := bytes.IndexByte(b, '\n') + 1
		if n == 0 {
			r.End = f.pos(end)
			return r, nil
		}
		b = b[n:]
	}
	rest := add(&r, b, hide)
	switch {
	case len(rest) == maxPart: // nothing else fits before it
		r.Lines = append(r.Lines, line(rest, true, hide))
		r.End = f.pos(end)
	default:
		r.End = f.pos(end - int64(len(rest)))
		if len(rest) > 0 && end == f.size {
			l := line(rest, false, hide)
			r.Unfinished = &l
		}
	}
	return r, nil
}

// add adds the whole lines of b, and returns what is left.
func add(r *protocol.LogsResult, b []byte, hide *redact.Filter) []byte {
	for {
		n := bytes.IndexByte(b, '\n')
		if n < 0 {
			return b
		}
		r.Lines = append(r.Lines, line(b[:n], false, hide))
		b = b[n+1:]
	}
}

func line(b []byte, cut bool, hide *redact.Filter) protocol.LogLine {
	b = bytes.TrimSuffix(b, []byte("\r"))
	mark := ""
	if cut || len(b) > maxLine {
		mark = " [the rest of this long line is only in the file]"
		b = b[:min(len(b), maxLine)]
		// No part of a word, which could be the beginning of a key that is
		// then not recognised. Without any space the end must do.
		if n := bytes.LastIndexAny(b, " \t"); n >= 0 && len(b)-n < 1024 {
			b = b[:n]
		} else {
			b = b[:max(0, len(b)-1024)]
		}
	}
	text := redact.Keys(Clean(b))
	l := protocol.LogLine{Text: text + mark}
	if h := hide.Hide(text); h != text {
		l.Hidden = h + mark
	}
	return l
}

// Clean makes text of any bytes. What is not normal text, such as the codes
// that change a terminal, becomes visible, for example \x1b or \u202e.
func Clean(b []byte) string {
	var out strings.Builder
	out.Grow(len(b))
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		switch {
		case r == utf8.RuneError && n == 1, r < ' ' && r != '\t', r == 0x7f:
			fmt.Fprintf(&out, `\x%02x`, b[0])
		case r == '\t' || unicode.IsPrint(r):
			out.WriteRune(r)
		case r > 0xffff:
			fmt.Fprintf(&out, `\U%08x`, r)
		default:
			fmt.Fprintf(&out, `\u%04x`, r)
		}
		b = b[n:]
	}
	return out.String()
}
