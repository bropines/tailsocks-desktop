package taildrive

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// response is one entry of WebDAV's "multistatus".
type response struct {
	Href  string `xml:"DAV: href"`
	Props []struct {
		Length     string    `xml:"DAV: prop>getcontentlength"`
		Modified   string    `xml:"DAV: prop>getlastmodified"`
		Collection *struct{} `xml:"DAV: prop>resourcetype>collection"`
	} `xml:"DAV: propstat"`
}

// read takes the entries of a folder whose path has depth names. Of a large
// folder it never keeps much more than the page that is wanted.
func read(in io.Reader, depth int, after *protocol.DriveAfter, limit int) (l protocol.DriveList, err error) {
	var last protocol.DriveEntry
	if after != nil {
		last = protocol.DriveEntry{Name: after.Name, Folder: after.Folder}
	}
	l.Entries = []protocol.DriveEntry{}
	cut := func() {
		slices.SortFunc(l.Entries, compare)
		// The app needs each entry once.
		l.Entries = slices.CompactFunc(l.Entries, func(a, b protocol.DriveEntry) bool { return compare(a, b) == 0 })
		l.Entries = l.Entries[:min(len(l.Entries), limit+1)]
	}
	d := xml.NewDecoder(in)
	whole, file := false, false // file: what was asked for is one
	for {
		token, err := d.Token()
		if err == io.EOF && whole {
			break
		}
		if err != nil {
			return l, fmt.Errorf("the list cannot be read: %w", err)
		}
		if end, ok := token.(xml.EndElement); ok && end.Name.Local == "multistatus" {
			whole = true
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Space != "DAV:" || start.Name.Local != "response" {
			continue
		}
		var r response
		if err := d.DecodeElement(&r, &start); err != nil {
			return l, fmt.Errorf("the list cannot be read: %w", err)
		}
		e, inside := r.entry(depth)
		switch {
		case !inside:
			file = file || !e.Folder && e.Size >= 0
		case !usable(e.Name):
			l.Skipped++
		case after == nil || compare(e, last) > 0:
			l.Entries = append(l.Entries, e)
			if len(l.Entries) >= 4*(limit+1) {
				cut()
			}
		}
	}
	if file && len(l.Entries) == 0 && l.Skipped == 0 {
		return l, &Problem{protocol.DriveNotFolder, "this is a file, not a folder"}
	}
	cut()
	if len(l.Entries) > limit {
		l.Entries, l.More = l.Entries[:limit], true
	}
	return l, nil
}

// entry takes the name from the end of the address. inside is false for the
// folder itself, which is in its own list and gets no name. A name that cannot be read, or is
// not directly in the folder, is empty.
func (r *response) entry(depth int) (e protocol.DriveEntry, inside bool) {
	path := strings.TrimSpace(r.Href)
	if _, rest, ok := strings.Cut(path, "://"); ok { // a full address
		_, path, _ = strings.Cut(rest, "/")
	}
	path = strings.Trim(path, "/")
	// The names are still escaped, so a "/" in one of them does not count.
	names := strings.Count(path, "/") + 1
	e.Size = -1
	if path == "" {
		return e, false
	}
	for _, p := range r.Props {
		e.Folder = e.Folder || p.Collection != nil
		if n, err := strconv.ParseInt(strings.TrimSpace(p.Length), 10, 64); err == nil && n >= 0 {
			e.Size = n
		}
		if t, err := http.ParseTime(strings.TrimSpace(p.Modified)); err == nil {
			e.Modified = max(t.Unix(), 0)
		}
	}
	if e.Folder {
		e.Size = -1
	}
	if names == depth {
		return e, false
	}
	if name, err := url.PathUnescape(path[strings.LastIndexByte(path, '/')+1:]); err == nil && names == depth+1 {
		e.Name = name
	}
	return e, true
}
