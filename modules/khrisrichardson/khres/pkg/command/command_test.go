// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package command_test

import (
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// TestFailed checks that an error quotes the end of what the tool printed, and
// no more, and wraps its reason.
func TestFailed(t *testing.T) {
	t.Parallel()

	reason := errors.New("reason")

	if got := command.Failed(reason, " \n").Error(); got != "the tool could not run: reason" {
		t.Errorf("got %q", got)
	}

	err := command.Failed(reason, "first"+strings.Repeat("é", 2048)+"last\n")
	if got := err.Error(); !errors.Is(err, reason) || strings.Contains(got, "first") ||
		!strings.HasSuffix(got, "last") || len(got) > 2200 {
		t.Errorf("got %d bytes: %q", len(got), got)
	}
}

// TestEnvironment checks that a tool sees its request's variables and its runner's,
// that one both set is an error that names it, whatever they hold, as is a
// runner's that has no variable's name, and that neither map changes.
func TestEnvironment(t *testing.T) {
	t.Parallel()

	const flags, mod, kept, cache = "GOFLAGS", "-mod=mod", "GOMODCACHE", "/cache"

	request := &command.Request{Env: map[string]string{flags: mod}}
	places := map[string]string{kept: cache}

	got, err := request.Environment(places)
	if want := map[string]string{flags: mod, kept: cache}; err != nil ||
		!maps.Equal(got, want) || len(request.Env) != 1 || len(places) != 1 {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}

	for want, places := range map[string]map[string]string{
		"sets " + flags + ", ": {flags: mod, kept: cache},
		`"A=B" is not`:         {"A=B": ""},
	} {
		if got, err := request.Environment(places); err == nil ||
			!strings.Contains(err.Error(), want) || strings.Contains(err.Error(), kept) {
			t.Errorf("%v: got %v, %v, want an error that says %q", places, got, err, want)
		}
	}
}
