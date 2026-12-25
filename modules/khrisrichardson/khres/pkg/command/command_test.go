// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package command_test

import (
	"errors"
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
