package taildrive

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// names are the files, with their sizes, and the folders.
func (t *Tree) names() (all []string) {
	for n := range t.Folders {
		all = append(all, strings.Join(append([]string{""}, t.Inside(n)...), "/")+"/")
	}
	for _, f := range t.Files {
		all = append(all, fmt.Sprint(strings.Join(append(append([]string{""}, t.Inside(f.Folder)...), f.Name), "/"), " ", f.Size))
	}
	slices.Sort(all)
	return all
}

// As in Android's TaildriveDownloadPlanTest: also the empty folder is found.
func TestWalkWithTheCore(t *testing.T) {
	folder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(folder, "Season 2", "Extras & more", "Empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		"notes.txt": "12345", "Season 2/e01.mkv": "1", "Season 2/Extras & more/trailer #1.mp4": "333",
	} {
		if err := os.WriteFile(filepath.Join(folder, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tree, err := core(t, folder).Walk(t.Context(), []string{"me@example.com"}, []string{"nas", "docs"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"/", "/Season 2/", "/Season 2/Extras & more/", "/Season 2/Extras & more/Empty/",
		"/Season 2/Extras & more/trailer #1.mp4 3", "/Season 2/e01.mkv 1", "/notes.txt 5",
	}
	if got := tree.names(); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := tree.Counts(); got != (protocol.DriveTree{Files: 3, Folders: 4, Size: 9}) || tree.Over != "" {
		t.Errorf("%+v, over %q", got, tree.Over)
	}
	for n, f := range tree.Folders[1:] {
		if f.Parent > n { // which is the one before
			t.Errorf("%q is before its folder", f.Name)
		}
	}
}

// share is a device with a folder for each path. A path that is missing is
// answered with its status.
func share(t *testing.T, folder func(path string) (status int, body string)) Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PROPFIND" {
			t.Errorf("a walk must not use %s", r.Method)
		}
		status, body := folder(r.URL.Path)
		w.WriteHeader(status)
		io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return dialer(server.Listener.Addr().String())
}

func sized(path, size string) string {
	return fmt.Sprintf(`<D:multistatus xmlns:D="DAV:"><D:response><D:href>%s</D:href><D:propstat><D:prop>`+
		`<D:getcontentlength>%s</D:getcontentlength></D:prop></D:propstat></D:response></D:multistatus>`, path, size)
}

func TestWalkLimits(t *testing.T) {
	many := make([]string, 0, MaxEntries)
	for n := range MaxEntries {
		many = append(many, fmt.Sprintf("/nas/docs/%d", n))
	}
	deep := strings.Repeat("/a", MaxDepth)
	for _, tt := range []struct {
		what   string
		folder func(path string) string
		over   string
	}{
		{"a link that leads back", func(path string) string { return page(path + "/loop/") }, protocol.DriveOverDepth},
		{"as deep as it may be", func(path string) string {
			if strings.HasSuffix(path, deep) {
				return page(path + "/file")
			}
			return page(path + "/a/")
		}, ""},
		{"many links that lead back", func(path string) string {
			var all []string
			for n := range 9 {
				all = append(all, fmt.Sprintf("%s/%d/", path, n))
			}
			return page(all...)
		}, protocol.DriveOverEntries},
		{"one entry less than too many", func(string) string { return page(many[1:]...) }, ""}, // with the folder itself
		{"one too many", func(string) string { return page(many...) }, protocol.DriveOverEntries},
		{"as large as it may be", func(path string) string { return sized(path+"/a", fmt.Sprint(MaxSize)) }, ""},
		{"too large", func(path string) string { return sized(path+"/a", fmt.Sprint(MaxSize+1)) }, protocol.DriveOverSize},
		{"larger than a number can be", func(path string) string {
			return strings.Replace(page(path+"/a", path+"/b"), ">7<", ">9223372036854775807<", 2)
		}, protocol.DriveOverSize},
	} {
		c := share(t, func(path string) (int, string) { return http.StatusMultiStatus, tt.folder(path) })
		tree, err := c.Walk(t.Context(), nil, []string{"nas", "docs"})
		if err != nil {
			t.Errorf("%s: %v", tt.what, err)
			continue
		}
		if tree.Over != tt.over || tree.Size < 0 || len(tree.Files)+len(tree.Folders) > MaxEntries+1 {
			t.Errorf("%s: over %q, want %q: %+v", tt.what, tree.Over, tt.over, tree.Counts())
		}
	}
}

func TestWalkSkipsWhatCannotBeUsed(t *testing.T) {
	var status atomic.Int32
	c := share(t, func(path string) (int, string) {
		switch {
		case strings.HasSuffix(path, "/locked"):
			return int(status.Load()), ""
		case strings.HasSuffix(path, "/open"):
			return http.StatusMultiStatus, page(path+"/b", path+"/%2e%2e/", path+"/..%2fevil", path+"/b%00")
		}
		return http.StatusMultiStatus, strings.Replace(page(path+"/no-size", path+"/a", path+"/locked/", path+"/open/"), ">7<", "><", 1)
	})
	walk := func(path ...string) (*Tree, error) { return c.Walk(t.Context(), nil, path) }
	for _, code := range []int32{http.StatusForbidden, http.StatusNotFound, http.StatusBadGateway} {
		status.Store(code)
		tree, err := walk("nas", "docs")
		if err != nil {
			t.Fatal(code, err)
		}
		want := []string{"/", "/a 7", "/locked/", "/open/", "/open/b 7"}
		if got := tree.names(); !slices.Equal(got, want) || tree.Skipped != 4 || tree.Unlisted != 1 {
			t.Errorf("%d: %q, want %q: %+v", code, got, want, tree.Counts())
		}
	}
	// This is about the whole folder, so nothing is known.
	if tree, err := walk("nas", "locked"); err == nil {
		t.Errorf("the folder itself: %+v", tree)
	}
	// This would also be about the next one.
	status.Store(http.StatusGatewayTimeout)
	var p *Problem
	if tree, err := walk("nas", "docs"); !errors.As(err, &p) || p.Code != protocol.DriveTimeout {
		t.Errorf("after a timeout: %+v, %v", tree, err)
	}
	if _, err := walk("nas", ".."); !errors.Is(err, ErrPath) {
		t.Errorf("a path that goes up: %v", err)
	}
}

// A link to a folder may be listed as a file.
func TestAFolderIsNoFile(t *testing.T) {
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	body, _, err := core(t, folder).Open(t.Context(), []string{"me@example.com"}, []string{"nas", "docs", "a"})
	if !errors.Is(err, ErrNotFile) {
		t.Errorf("%v, %v", body, err)
	}
}
