// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
)

// A line is harmless only when a listed one starts it and the CLI ran with the argument
// that one asks for. Every other line is returned, but a blank one says nothing.
func TestUnlisted(t *testing.T) {
	const (
		moduleMode = "-m"
		ignoring   = "Ignoring internal package example.com/widget/internal"
		skipped    = "skipped widget.go"
	)

	harmless := []cli.HarmlessLine{
		{Prefix: "Ignoring internal package ", Argument: moduleMode, Reason: "why"},
		{Prefix: "note: ", Reason: "why"},
	}

	for name, c := range map[string]struct {
		args         []string
		stderr, want string
	}{
		"nothing":              {},
		"blank":                {stderr: "\n \n"},
		"listed":               {args: []string{moduleMode}, stderr: ignoring + "\nnote: widget\r\n"},
		"without the argument": {stderr: ignoring, want: ignoring},
		"beside a listed one": {
			args: []string{moduleMode}, stderr: ignoring + "\n" + skipped, want: skipped,
		},
		"not at its start": {stderr: "a note: widget", want: "a note: widget"},
	} {
		if got := cli.Unlisted(harmless, c.args, c.stderr); got != c.want {
			t.Errorf("%s: Unlisted = %q, want %q", name, got, c.want)
		}
	}
}
