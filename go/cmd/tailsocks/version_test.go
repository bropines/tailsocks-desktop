package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// "tailsocks --version" needs no layer and prints what the build set.
func TestVersionNeedsNoLayer(t *testing.T) {
	old, oldBuild := version, build
	defer func() { version, build = old, oldBuild }()
	version, build = "9.9.9-beta.1", "20260101000000"
	for _, arg := range []string{"--version", "-version", "version"} {
		var out, errOut bytes.Buffer
		if code := run(context.Background(), []string{arg}, strings.NewReader(""), &out, &errOut); code != 0 {
			t.Fatalf("%s: code %d: %s", arg, code, errOut.String())
		}
		if got := out.String(); got != "tailsocks 9.9.9-beta.1 (20260101000000)\n" {
			t.Fatalf("%s: %q", arg, got)
		}
	}
}
