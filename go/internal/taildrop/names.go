package taildrop

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxName is the longest file name, in bytes, on the usual file systems.
const maxName = 255

// portable makes a name that every system takes as one file or folder. Dots
// in the middle are fine, also two of them.
func portable(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r == utf8.RuneError || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimRight(name, ". ") // Windows drops them without a word
	if name == "" {
		return "_"
	}
	if reserved(name) {
		name = "_" + name
	}
	return name
}

// foreign is portable for a name that no tailscaled has checked. Like it, this
// also takes away what cannot be seen, such as marks that turn text around.
// The result is never too long.
func foreign(name string) string {
	name = portable(strings.Map(func(r rune) rune {
		if !unicode.IsGraphic(r) {
			return '_'
		}
		return r
	}, name))
	ext := filepath.Ext(name)
	if len(ext) > maxName/2 { // not really an extension
		ext = ""
	}
	// Once more: the end that was cut off may have hidden a dot or a space.
	return portable(cut(strings.TrimSuffix(name, ext), maxName-len(ext)) + ext)
}

// reserved reports whether Windows takes the name for a device. The
// extension does not matter: "con.txt" is the console too.
func reserved(name string) bool {
	stem, _, _ := strings.Cut(name, ".")
	stem = strings.ToUpper(strings.TrimRight(stem, " "))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	for _, port := range []string{"COM", "LPT"} {
		if n, ok := strings.CutPrefix(stem, port); ok && utf8.RuneCountInString(n) == 1 {
			return strings.Contains("0123456789¹²³", n)
		}
	}
	return false
}

// folderName is the name of an account's own folder. The ID keeps two accounts
// with one name apart, also where upper and lower case are the same.
func folderName(name, id string) string {
	name = strings.TrimLeft(strings.TrimSpace(name), ".") // not a hidden one
	return portable(cut(portable(name), 80)) + "-" + cut(id, 6)
}

// numbered is the name that a browser would choose if n files with this name
// are there: "a.txt", "a (1).txt" and so on.
func numbered(name string, n int) string {
	if n == 0 {
		return name
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" { // ".profile" has no extension
		stem, ext = ext, ""
	}
	if s, ok := strings.CutSuffix(stem, ".tar"); ok && s != "" {
		stem, ext = s, ".tar"+ext
	}
	number := fmt.Sprintf(" (%d)", n)
	if len(ext) > maxName/2 { // not really an extension
		stem, ext = stem+ext, ""
	}
	return cut(stem, maxName-len(number)-len(ext)) + number + ext
}

// cut shortens s to at most n bytes of whole characters.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
