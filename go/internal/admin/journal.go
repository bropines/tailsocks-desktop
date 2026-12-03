package admin

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

const (
	// The newest ones stay, as in Android's AdminAuditLog.kt.
	journalEntries = 500
	journalSize    = 2 << 20 // then the old ones are removed
)

// journal has one line for the beginning of each change, which says that its
// result is not known, and one with the same ID for its end. So it is also
// right after a crash. Only the user can read the file.
type journal struct {
	path string
	mu   sync.Mutex
}

type journalLine struct {
	Change string `json:"change"` // its ID
	protocol.AdminEntry
}

func (j *journal) write(line journalLine) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	b, err := json.Marshal(line)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(j.path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(j.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	// It begins a new line: a crash may have left a half one.
	_, err = f.Write(slices.Concat([]byte("\n"), b, []byte("\n")))
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// trim removes the oldest ones if the file is too large.
func (j *journal) trim() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if info, err := os.Stat(j.path); err != nil || info.Size() <= journalSize {
		return nil
	}
	all, _, err := j.read() // what is damaged was shown as that until now
	if err != nil {
		return err
	}
	var out bytes.Buffer
	for _, line := range all[max(len(all)-journalEntries, 0):] {
		b, err := json.Marshal(line)
		if err != nil {
			return err
		}
		out.Write(b)
		out.WriteByte('\n')
	}
	return account.WriteFile(j.path, out.Bytes())
}

// read returns one line for each change, the oldest first. It needs mu.
func (j *journal) read() (all []journalLine, damaged int, err error) {
	f, err := os.Open(j.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	} else if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	place := map[string]int{}
	in := bufio.NewScanner(f)
	in.Buffer(nil, 1<<20)
	for in.Scan() {
		if len(bytes.TrimSpace(in.Bytes())) == 0 {
			continue
		}
		var line journalLine
		if json.Unmarshal(in.Bytes(), &line) != nil || line.Change == "" {
			damaged++
			continue
		}
		if n, ok := place[line.Change]; ok {
			all[n] = line
			continue
		}
		place[line.Change] = len(all)
		all = append(all, line)
	}
	return all, damaged, in.Err()
}

// Journal has the newest change first.
func (c *Console) Journal() protocol.AdminJournal {
	c.journal.mu.Lock()
	all, damaged, err := c.journal.read()
	c.journal.mu.Unlock()
	out := protocol.AdminJournal{Entries: []protocol.AdminEntry{}}
	for _, line := range slices.Backward(all) {
		if len(out.Entries) == journalEntries {
			break
		}
		out.Entries = append(out.Entries, line.AdminEntry)
	}
	if damaged > 0 {
		err = errors.Join(err, fmt.Errorf("%d damaged lines in %s", damaged, c.journal.path))
	}
	if err != nil {
		out.Problem = err.Error()
	}
	return out
}

func joined(all []string) string { return clean(strings.Join(all, ", ")) }
