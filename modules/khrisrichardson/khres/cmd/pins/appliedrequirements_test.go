// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"
)

// A version stands when Go lists it, whatever the case of its module's path. One it does
// not list is missing, and of a module it could not list nothing is known.
func TestListedVersion(t *testing.T) {
	const listed = "v1.0.0"

	down := errors.New("no such host")
	standing := listedVersion(map[string]*requirements.Versions{
		"example.com/Upper": {Listed: []string{listed}},
		"one.invalid/x":     {Err: down},
	})

	if got, err := standing(t.Context(), "example.com/upper", listed); err != nil ||
		got.Missing+got.Withdrawn != "" {
		t.Errorf("standing = %+v, %v; want a version that stands", got, err)
	}

	if got, err := standing(t.Context(), "example.com/upper", "v1.1.0"); err != nil ||
		got.Missing == "" {
		t.Errorf("standing = %+v, %v; want one that is missing", got, err)
	}

	for name, want := range map[string]error{"one.invalid/x": down, "example.com/z": errUnlisted} {
		if _, err := standing(t.Context(), name, listed); !errors.Is(err, want) {
			t.Errorf("standing of %s: %v; want %v", name, err, want)
		}
	}
}
