package agents

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bropines/tailsocks-desktop/go/internal/redact"
	"github.com/bropines/tailsocks-desktop/go/internal/words"
)

const (
	mcpMaxName   = 253      // characters, as long as a full host name
	mcpMaxText   = 1000     // characters of a message or a log line
	mcpMaxPolicy = 32 << 10 // characters of a policy text
	mcpMaxList   = 40 << 10 // bytes of all entries in one answer
	mcpCut       = " [cut]" // at the end of a text that was too long
)

// mcpFilter hides what package redact hides, and the user's home folder. The
// layer does the same in its logs, but not in its other texts.
func mcpFilter() (hide func(string) string) {
	known, names := map[string]string{}, map[string]string{}
	if home, err := os.UserHomeDir(); err == nil {
		homes := []string{home}
		// The layer uses the real path of its data folder.
		if real, err := filepath.EvalSymlinks(home); err == nil {
			homes = append(homes, real)
		}
		for _, h := range homes {
			h = filepath.Clean(h)
			known[h], known[filepath.ToSlash(h)] = "~", "~"
			if name := filepath.Base(h); name != "root" {
				names[name] = "[user]"
			}
		}
	}
	// The folder may have still other paths, such as /mnt/home/me, but all have
	// its name. This needs a second filter: the first one passes over the whole
	// path if it is only a part of another one.
	folders, rest := redact.New(known), redact.New(names)
	return func(s string) string { return rest.Hide(folders.Hide(s)) }
}

// mcpText makes the texts of one answer safe. A text is cut only after
// everything in it is hidden: half a key would not be recognised.
type mcpText struct {
	hide func(string) string
	// others hides the accounts that the token is not for: the layer's texts
	// can name them, such as the one that uses a port.
	others *strings.Replacer
	cut    int // how many texts were too long
}

func (t *mcpText) own(s string) string {
	if t.others == nil {
		return s
	}
	return t.others.Replace(s)
}

// name is for what is needed unchanged to find something, such as the name or
// the address of a device. Only secrets are hidden in it.
func (t *mcpText) name(s string) string {
	if strings.Contains(s, "/") { // it may be a link for a login, also without https://
		return t.text(s)
	}
	return t.short(redact.Keys(words.Clean(s)), mcpMaxName)
}

// text is for messages. It makes one line of them.
func (t *mcpText) text(s string) string {
	return t.short(t.hide(words.Clean(strings.Join(strings.Fields(t.own(s)), " "))), mcpMaxText)
}

func (t *mcpText) logLine(s string) string {
	return t.short(t.hide(words.CleanLog(t.own(s))), mcpMaxText)
}

// policy keeps newlines and tabs so ACL files stay readable, cleans control
// characters, and hides secrets and keys.
func (t *mcpText) policy(s string) string {
	clean := strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, t.own(s))
	return t.short(redact.Keys(clean), mcpMaxPolicy)
}

func (t *mcpText) short(s string, most int) string {
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	t.cut++
	return string([]rune(s)[:most]) + mcpCut
}
