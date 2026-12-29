// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package requirements_test

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"
)

// TestReadVersions checks that each module go list names has its versions, or why Go could
// not list them, and that output cut short is refused.
func TestReadVersions(t *testing.T) {
	const (
		oldest, middle, newest = "v0.9.0", "v0.10.0", "v0.38.0"

		listed = `{"Path": "example.com/a", "Versions": ["` + oldest + `", "` + middle + `", "` +
			newest + `"]}
{"Path": "example.com/none"}
{"Path": "one.invalid/x", "Error": {"Err": "no such host"}}
`
	)

	of, err := requirements.ReadVersions(listed)
	if err != nil {
		t.Fatal(err)
	}

	for version, want := range map[string][]string{
		oldest: {middle, newest}, newest: {},
		"v0.0.0-20261201000000-0123456789ab": {oldest, middle, newest},
	} {
		if got := of["example.com/a"].NewerThan(version); !slices.Equal(got, want) {
			t.Errorf("newer than %s: %v; want %v", version, got, want)
		}
	}

	if of["example.com/a"].Has("v0.20.0") || !of["example.com/a"].Has(middle) {
		t.Errorf("a version is listed that is not, or %s is not", middle)
	}

	if none := of["example.com/none"]; none.Err != nil || len(none.Listed) != 0 {
		t.Errorf("a module with no versions: %+v", none)
	}

	if of["one.invalid/x"].Err == nil {
		t.Error("a module Go could not list has no error")
	}

	if _, err := requirements.ReadVersions(listed[:40]); err == nil {
		t.Error("output cut short is read as if whole")
	}
}
