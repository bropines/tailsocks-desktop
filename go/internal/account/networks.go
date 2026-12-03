package account

import (
	"strings"
	"unicode"

	"tailscale.com/net/exitallow"
)

// ParseNetworks checks a list of networks as a person enters it, with the
// same rules as tailscaled, and returns it in one form.
func ParseNetworks(s string) (string, error) {
	list, err := exitallow.Parse(strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || unicode.IsSpace(r)
	}), ","))
	if err != nil {
		return "", err
	}
	out := make([]string, len(list))
	for n, p := range list {
		out[n] = p.String()
	}
	return strings.Join(out, ","), nil
}
