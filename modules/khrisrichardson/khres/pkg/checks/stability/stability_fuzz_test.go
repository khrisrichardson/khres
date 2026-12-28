// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package stability_test

import (
	"io"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/checks/stability"
)

// FuzzLoad checks that go list -json output and the source it names, however
// malformed, load or fail without a panic, and that what loads analyzes.
func FuzzLoad(f *testing.F) {
	f.Add(`{"ImportPath":"r/core","Dir":"r/core","GoFiles":["core.go"]}`,
		"package core\n\ntype I interface{}\n\ntype S struct{}\n")
	f.Add(`{"ImportPath":"r/x","Dir":"r/x","GoFiles":["x.go"],"Imports":["r/core"]}`+
		`{"ImportPath":"r/core"}`, "package x\n")

	f.Fuzz(func(_ *testing.T, list, source string) {
		open := func(string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(source)), nil
		}

		packages, err := stability.Load(strings.NewReader(list), open)
		if err != nil {
			return
		}

		stability.Analyze(packages)
	})
}
