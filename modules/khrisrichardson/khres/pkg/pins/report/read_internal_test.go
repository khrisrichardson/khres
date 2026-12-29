// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package report

import (
	"reflect"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// Read gives back what Write was given, of pins in every state, and of two pins of one
// package that a lookup found different things of.
func TestReadWritten(t *testing.T) {
	elsewhere := tagged(was)
	elsewhere.File = "other.yaml"

	image := marker.Pin{
		File: "env.yaml", Purl: "pkg:oci/x?repository_url=ghcr.io/o/x", Version: was,
		Algorithm: "sha256", Digest: digest,
	}
	newer := image
	newer.Version = next

	named := func(version string) marker.Pin {
		p := tagged(version)
		p.Purl = "pkg:github/o/" + version

		return p
	}

	older, to, waits := named("v2"), named("v2"), named("v2")
	older.Version, to.Version, waits.Version = "v2.0.1", "v2.1.0", "v3.0.0"

	held := named("v3")
	held.Version = "v3.1.0"

	found := []Found{
		{Pin: tagged(was), State: Current, Withdrawn: useB},
		{Pin: elsewhere, State: Follows},
		{Pin: named("v1"), Why: "refused"},
		{
			Pin: image, State: Moves, To: newer, Published: published, Newer: "v3.0.0",
			Fixes: true, Why: flaw,
		},
		{
			Pin: named("v2"), State: Moves, To: to, Older: []marker.Pin{older},
			Waits: &Waits{To: waits, Why: patchOnly},
		},
		{Pin: named("v3"), State: Held, To: held, Why: tooYoung},
	}

	text, err := Write(found, []string{"no answer"})
	if err != nil {
		t.Fatal(err)
	}

	pins := make([]marker.Pin, len(found))
	for i := range found {
		pins[i] = found[i].Pin
	}

	got, problems, err := Read(text, append(slices.Clone(pins), named("v4")))
	if err != nil || !slices.Equal(problems, []string{"no answer"}) {
		t.Fatalf("Read has the problems %q, %v", problems, err)
	}

	for i := range found {
		if !reflect.DeepEqual(got[i], found[i]) {
			t.Errorf("Read = %+v\nwant %+v", got[i], found[i])
		}
	}

	if last := got[len(found)]; last.State != Unreadable || last.Why == "" {
		t.Errorf("a pin with no entry = %+v; want it unreadable, and why", last)
	}

	if _, _, err := Read("{", nil); err == nil {
		t.Error("Read of no report: want an error")
	}
}
