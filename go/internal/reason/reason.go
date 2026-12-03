// Package reason gives errors the codes of protocol/reasons.go. It never
// changes their words.
package reason

import (
	"errors"

	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
)

type coded struct {
	error
	code string
}

func (c coded) Unwrap() error { return c.error }

// Because is err with this code, unless it already has one: what happened
// first says more. Nil stays nil.
func Because(code string, err error) error {
	if err == nil || Of(err) != "" {
		return err
	}
	return coded{err, code}
}

// Of is the code of err, or "". A full disk explains everything else.
func Of(err error) string {
	if diskFull(err) {
		return protocol.ReasonDisk
	}
	var c coded
	if errors.As(err, &c) {
		return c.code
	}
	return ""
}
