// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package semantic_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/semantic"
)

// TestVersionField checks that a floor may raise a VersionField in the order of semantic versions,
// and that what is no rise or no version is refused.
func TestVersionField(t *testing.T) {
	const (
		first  = "1.0.0"
		noRise = "no rise"
	)

	for _, tc := range []struct {
		name, was, is string
		// says is what the error says, or empty for a rise.
		says string
	}{
		{"a rise", "1.9.0", "1.10.0", ""},
		{"a rise after a v", "v1.9.0", "v1.10.0", ""},
		{"a rise to the release", "1.0.0-rc.1", first, ""},
		{"a rise of two numbers", "1.9", "1.10", ""},
		{"a fall", "1.10.0", "1.9.0", noRise},
		{"a fall to a candidate", first, "1.0.0-rc.1", noRise},
		{"another build", "1.0.0+a", "1.0.0+b", noRise},
		{"another form", first, "v1.1.0", "not written alike"},
		{"a word", first, "latest", "the field a.version: \"latest\" is no semantic version"},
		{"four numbers", first, "1.0.0.1", "\"1.0.0.1\" is no semantic version"},
		{"a range", first, "\">=1.1.0\"", "is no semantic version"},
	} {
		part := semantic.VersionField("a", "version")
		was, is := values(t, part, tc.was), values(t, part, tc.is)

		kept, rose, err := part.Rises(was, is)
		if tc.says != "" {
			if err == nil || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("%s: Rises = %v, want an error that says %q", tc.name, err, tc.says)
			}

			continue
		}

		if err != nil || !slices.Equal(kept, was) || !slices.Equal(rose, []string{"a.version"}) {
			t.Errorf("%s: Rises = %q, %q, %v", tc.name, kept, rose, err)
		}
	}
}

// TestRegistered checks that a declaration may call VersionField, and floor a part of it.
func TestRegistered(t *testing.T) {
	if err := declaration.RefusedParts(); err != nil {
		t.Fatal(err)
	}

	key := declaration.PartKey{
		ImportPath: "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/" +
			"declaration/semantic",
		Name: "VersionField",
	}
	if _, ok := declaration.RegisteredPart(key); !ok {
		t.Errorf("no part is registered as %s", key)
	}

	floor := declaration.Output{
		Kind: declaration.Shared, Paths: []string{"a.yaml"},
		Part: semantic.VersionField("version"), Floor: true,
	}
	if err := floor.Validate(); err != nil {
		t.Error(err)
	}
}

// values returns what part owns of a file whose field is version.
func values(t *testing.T, part declaration.Part, version string) []declaration.Value {
	t.Helper()

	m, err := part.Mask("a:\n  version: " + version + "\n")
	if err != nil {
		t.Fatal(err)
	}

	return m.Values
}
