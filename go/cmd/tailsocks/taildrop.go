package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bropines/tailsocks-desktop/go/internal/client"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

// send sends files and waits for the end. If it is interrupted, it cancels
// those that are not sent yet.
func (a *app) send(args []string) error {
	rest, err := parse(a.flags(), args, 3, max(3, len(args)))
	if err != nil {
		return err
	}
	var files []string
	for _, f := range rest[2:] {
		if f == "" {
			break // parse has filled up the end
		}
		// tailsocksd has another current folder.
		path, err := filepath.Abs(f)
		if err != nil {
			return err
		}
		files = append(files, path)
	}
	c, acc, err := a.openAccount(rest[0], a.connectOrStart)
	if err != nil {
		return err
	}
	defer c.Close()
	if acc, err = a.wait(acc.ID, stateTimeout, devices); err != nil {
		return err
	}
	node, err := findDevice(acc.Peers, rest[1])
	if err != nil {
		return err
	}
	var sends protocol.TaildropSendResult
	err = a.call(c, protocol.MethodTaildropSend, protocol.TaildropSendParams{ID: acc.ID, Node: node.ID, Files: files}, &sends)
	if err != nil {
		return err
	}
	failed, err := a.follow(acc.ID, sends.Sends)
	if err != nil {
		if a.ctx.Err() != nil {
			return errors.Join(err, cancelSends(c, acc.ID, sends.Sends))
		}
		return fmt.Errorf("it is not known whether the files were sent: %w", err)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d files were not sent", failed, len(sends.Sends))
	}
	return nil
}

func cancelSends(c *client.Client, id string, sends []string) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, s := range sends {
		err = errors.Join(err, c.Call(ctx, protocol.MethodTaildropCancel, protocol.TaildropSendID{ID: id, Send: s}, nil))
	}
	return err
}

// follow waits until the sends are over, and says what happened to each.
func (a *app) follow(id string, sends []string) (failed int, err error) {
	over, busy := map[string]bool{}, map[string]bool{}
	_, err = a.wait(id, 100*365*24*time.Hour, func(acc protocol.Account) (bool, error) {
		if acc.Taildrop == nil {
			return false, errors.New("this tailsocksd has no Taildrop")
		}
		for _, id := range sends {
			n := slices.IndexFunc(acc.Taildrop.Sends, func(s protocol.Send) bool { return s.ID == id })
			switch {
			case over[id]:
			case n < 0:
				return false, errors.New("they are no longer in the list")
			default:
				s := acc.Taildrop.Sends[n]
				switch s.State {
				case protocol.SendDone:
					fmt.Fprintf(a.out, "%s: sent to %s, %s\n", clean(s.Name), clean(s.NodeName), bytesText(s.Size))
				case protocol.SendFailed, protocol.SendCanceled:
					failed++
					a.complain("%s: %s", s.Name, cmp.Or(s.Error, "canceled"))
				default:
					if s.Busy && !busy[id] {
						a.complain("%s: the device is still busy with an earlier transfer of a file with this name; trying again", s.Name)
					}
					busy[id] = s.Busy
					continue
				}
				over[id] = true
			}
		}
		return len(over) == len(sends), nil
	})
	return failed, err
}

func (a *app) received(args []string) error {
	fs := a.flags()
	asJSON := fs.Bool("json", false, "")
	names, err := parse(fs, args, 0, 1)
	if err != nil {
		return err
	}
	c, acc, err := a.openAccount(names[0], a.connect)
	if err != nil {
		return err
	}
	defer c.Close()
	if acc.Taildrop == nil {
		return errors.New("this tailsocksd has no Taildrop")
	}
	text := ""
	if *asJSON {
		// All but what is sent. The lists are never null.
		t := *acc.Taildrop
		if text, err = jsonText(struct {
			Folder   string                  `json:"folder"`
			Problem  string                  `json:"problem"`
			Waiting  int                     `json:"waiting"`
			Incoming []protocol.IncomingFile `json:"incoming"`
			Received []protocol.ReceivedFile `json:"received"`
		}{
			t.Folder, t.Problem, t.Waiting,
			append([]protocol.IncomingFile{}, t.Incoming...), append([]protocol.ReceivedFile{}, t.Received...),
		}, true); err != nil {
			return err
		}
	} else {
		text = receivedText(*acc.Taildrop)
	}
	_, err = fmt.Fprint(a.out, text)
	return err
}

func receivedText(t protocol.Taildrop) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Folder: %s\n", cmp.Or(clean(t.Folder), "-"))
	if t.Problem != "" {
		fmt.Fprintf(&out, "Files that wait: %d. Problem: %s\n", t.Waiting, clean(t.Problem))
	}
	for _, f := range t.Incoming {
		state := bytesText(f.Speed) + "/s"
		if f.Stalled {
			state = "nothing arrives"
		}
		size := "?"
		if f.Size >= 0 {
			size = bytesText(f.Size)
		}
		fmt.Fprintf(&out, "Incoming: %s from %s, %s of %s, %s\n",
			clean(f.Name), cmp.Or(clean(f.From), "?"), bytesText(f.Received), size, state)
	}
	if len(t.Received) == 0 {
		out.WriteString("No files were received.\n")
		return out.String()
	}
	rows := [][]string{{"TIME", "NAME", "FROM", "SIZE", "FILE"}}
	var notes strings.Builder
	for _, f := range t.Received {
		path := f.Path
		if f.Error != "" {
			path = "not received"
			fmt.Fprintf(&notes, "%s: %s\n", clean(f.Name), clean(f.Error))
		}
		if f.Note != "" {
			fmt.Fprintf(&notes, "%s: %s\n", clean(f.Name), clean(f.Note))
		}
		rows = append(rows, []string{time.Unix(f.At, 0).Format(time.DateTime), f.Name, f.From, bytesText(f.Size), path})
	}
	return out.String() + table(rows) + notes.String()
}

func bytesText(n int64) string {
	if n < 1000 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	for _, unit := range []string{"kB", "MB", "GB"} {
		if v /= 1000; v < 1000 {
			return fmt.Sprintf("%.1f %s", v, unit)
		}
	}
	return fmt.Sprintf("%.1f TB", v/1000)
}
