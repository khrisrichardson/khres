// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/registry"
)

// A floor raises the pins of each kind of registry whose vulnerabilities osv.dev knows, and the
// reconcile holds it to rises by the order of their versions, so this program has the order of
// each. What registers one is imported by registrations.gen.go alone: a test that imported the
// sources of advisories would pass without it.
func TestFloors_Ordered(t *testing.T) {
	const was, is = "1.0.0", "1.0.1"

	parts := map[string]declaration.Part{
		"a: %s # pin: %s\n":                          pins.SourceSetters(),
		"package a\n\nconst a = \"%s\" // pin: %s\n": pins.GoPins(),
	}

	judged := 0

	for _, kind := range registry.Packages() {
		purl := kind + "/tool"
		if of, ok := registry.Of(purl); !ok || of.Ecosystem == "" {
			continue
		}

		judged++

		for file, part := range parts {
			if rose, err := rises(part, file, purl, was, is); err != nil || rose != 1 {
				t.Errorf("%s from %s to %s in %q = %d, %v; want one rise", purl, was, is, file, rose, err)
			}

			if rose, err := rises(part, file, purl, is, was); err == nil ||
				!strings.Contains(err.Error(), "which is no rise") {
				t.Errorf("%s from %s to %s in %q = %d, %v; want no rise", purl, is, was, file, rose, err)
			}
		}
	}

	if judged == 0 {
		t.Error("osv.dev knows no kind of registry, so nothing was judged")
	}
}

// rises returns how many values of part rose in file, a format of a version and a purl, when
// the version of purl moved from was to is.
func rises(part declaration.Part, file, purl, was, is string) (int, error) {
	before, err := part.Mask(fmt.Sprintf(file, was, purl))
	if err != nil {
		return 0, err
	}

	after, err := part.Mask(fmt.Sprintf(file, is, purl))
	if err != nil {
		return 0, err
	}

	_, rose, err := part.Rises(before.Values, after.Values)

	return len(rose), err
}
