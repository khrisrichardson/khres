// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package private_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/private"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The private modules are those the update policy names, as it writes them.
func TestOf(t *testing.T) {
	const want = "example.com/team,*.internal.example"

	kept, err := private.Of(t.Context(), tree.Files{
		private.File: "env:\n  GOPRIVATE: \"" + want + "\"\n",
	})
	if err != nil || kept != want {
		t.Errorf("Of = %q, %v; want %q", kept, err, want)
	}
}

// A workspace that names none has none, and one whose policy cannot be read is an error,
// since what is private there is not known.
func TestOfNone(t *testing.T) {
	for name, source := range map[string]tree.Files{
		"no policy": {}, "a policy without them": {private.File: "packageRules: []\n"},
	} {
		if kept, err := private.Of(t.Context(), source); err != nil || kept != "" {
			t.Errorf("%s: Of = %q, %v; want none", name, kept, err)
		}
	}

	if _, err := private.Of(t.Context(), tree.Files{
		private.File: "env:\n  GOPRIVATE: https://example.com/team\n",
	}); err == nil {
		t.Error("Of a policy that cannot be read: want an error")
	}
}
