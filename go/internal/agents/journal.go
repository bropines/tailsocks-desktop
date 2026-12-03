package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/bropines/tailsocks-desktop/go/internal/account"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// maxEvents is for changes, and again for everything else.
const maxEvents = 200

// journal has the last calls, for the user. It decides nothing. The same
// result again only counts, so that an agent that repeats itself does not
// push out the rest. Changes are never put together, and only changes push
// out changes, but never one that has not ended. Reads, refusals and
// measurements are the rest. It is saved when something new is added, and not
// for each repetition.
type journal struct {
	path    string
	events  []entry // the oldest first
	last    int64
	problem error
}

type entry struct {
	protocol.AgentEvent
	Change bool `json:"change,omitempty"`
	// Open stays if the layer ends before the call has ended.
	Open bool  `json:"open,omitempty"`
	id   int64 // of what this layer began, or 0
}

type journalData struct {
	Version int     `json:"version"`
	Events  []entry `json:"events"`
}

func (j *journal) open(path string) {
	j.path = path
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var d journalData
	if err == nil && (json.Unmarshal(b, &d) != nil || d.Version != storeVersion) {
		err = errors.New("the file is damaged or from another version")
	}
	if err != nil {
		j.problem = fmt.Errorf("the earlier calls cannot be read: %w", err)
		return
	}
	j.events = d.Events
	j.trim()
}

func (j *journal) trim() {
	for _, changes := range []bool{false, true} {
		n := 0
		for _, e := range j.events {
			if e.Change == changes {
				n++
			}
		}
		j.events = slices.DeleteFunc(j.events, func(e entry) bool {
			if n <= maxEvents || e.Change != changes || e.Open {
				return false
			}
			n--
			return true
		})
	}
}

func (j *journal) add(e protocol.AgentEvent) {
	if n := len(j.events); n > 0 && j.events[n-1].id == 0 && !j.events[n-1].Change {
		last := &j.events[n-1]
		same := last.AgentEvent
		same.At, same.Count = e.At, e.Count
		if same == e {
			last.At = e.At
			last.Count++
			return
		}
	}
	j.put(entry{AgentEvent: e})
}

// begin saves a change or a measurement before it is made. If the layer ends
// in between, it stays there as unknown. finish then says how it ended.
func (j *journal) begin(e protocol.AgentEvent, change bool) (id int64) {
	j.last++
	j.put(entry{AgentEvent: e, Change: change, Open: true, id: j.last})
	return j.last
}

func (j *journal) finish(id int64, result string) {
	if at := slices.IndexFunc(j.events, func(e entry) bool { return e.id == id }); at >= 0 {
		j.events[at].Result, j.events[at].Open = result, false
		j.trim()
		j.save()
	}
}

func (j *journal) put(e entry) {
	j.events = append(j.events, e)
	j.trim()
	j.save()
}

func (j *journal) save() {
	b, err := json.Marshal(journalData{storeVersion, j.events})
	if err == nil {
		err = account.WriteFile(j.path, b)
	}
	j.problem = nil
	if err != nil {
		j.problem = fmt.Errorf("the newest calls cannot be saved, so they will be missing after a restart: %w", err)
	}
}

func (j *journal) list() (newestFirst []protocol.AgentEvent, problem string) {
	out := make([]protocol.AgentEvent, 0, len(j.events))
	for _, e := range slices.Backward(j.events) {
		out = append(out, e.AgentEvent)
	}
	if j.problem != nil {
		problem = j.problem.Error()
	}
	return out, problem
}
