// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A workspace that accepts no vulnerability has no OpenVEX document: the checks
// that only consult the documents are not refused for it, and the one that
// examines them is.
func TestWithoutDocuments(t *testing.T) {
	none := func(model.Files) tree.Tree { return tree.Files{} }

	for name, tc := range map[string]struct {
		inputs  []string
		refused bool
	}{
		"crates":            {inputs: cratesFiles.Inputs},
		"npm":               {inputs: npmFiles.Inputs},
		"binaries":          {inputs: binariesFiles.Inputs},
		"accepted-binaries": {inputs: acceptedBinariesFiles.Inputs, refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := discovery.Resolve(t.Context(), model.Files{Inputs: tc.inputs}, none)

			var nothing *discovery.ExaminedNothingError

			got := errors.As(err, &nothing) && slices.ContainsFunc(nothing.StandIns,
				func(standIn string) bool {
					return standIn == vex.Documents || standIn == vex.OptionalDocuments
				})
			if got != tc.refused {
				t.Errorf("Resolve = %v; want it refused for the documents: %t", err, tc.refused)
			}
		})
	}
}
