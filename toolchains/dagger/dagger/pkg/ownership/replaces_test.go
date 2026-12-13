// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package ownership

import (
	"os"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

// ws is the import path every module of the workspace is below.
const ws = "github.com/khrisrichardson/khres/"

// The owner of the workspace replaces may change them, but not a held version,
// and the owners of the requirements and held versions may not change them.
func TestReplacesPart(t *testing.T) {
	b, err := os.ReadFile("testdata/port.go.mod")
	if err != nil {
		t.Fatal(err)
	}

	before := string(b)
	replaces := []workspace.Output{{
		Kind: workspace.Shared, Paths: []string{workspace.GoMods}, Part: workspace.Replaces(),
	}}
	port := []workspace.Output{
		{Kind: workspace.Shared, Paths: []string{workspace.GoMods}, Part: workspace.GoReplaces()},
		{Kind: workspace.Shared, Paths: []string{workspace.GoMods}, Part: workspace.Tidy()},
	}
	others := func(name string, o []workspace.Output) map[string][]workspace.Output {
		return map[string][]workspace.Output{name: o}
	}
	dropped := strings.Replace(before,
		"\t"+ws+"toolchains/git/git => ../../../../git/git\n", "", 1)
	held := strings.Replace(before,
		"github.com/google/uuid v1.6.0", "github.com/google/uuid v1.6.1", 1)
	checkChanges(t, "go.mod", before, []change{
		{"replaces drops a workspace replace", dropped, replaces, others("port", port), true},
		{"replaces moves a held version", held, replaces, others("port", port), false},
		{"port drops a workspace replace", dropped, port, others("replaces", replaces), false},
	})
}
