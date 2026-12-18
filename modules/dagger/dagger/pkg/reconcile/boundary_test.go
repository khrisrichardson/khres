// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package reconcile

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// toolchains is the import path every toolchain's packages are below.
const toolchains = "github.com/khrisrichardson/khres/modules/"

// engine is the import path of the engine's own packages.
const engine = toolchains + "dagger/dagger/pkg"

// The engine, with its tests, reaches no toolchain package, through what it
// imports or what those import in turn. .golangci.yml's engine rule checks only
// what a package imports itself, so without this, an allowed package could
// pull in a toolchain unseen.
func TestEngineReachesNoToolchain(t *testing.T) {
	root, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}").Output()
	if err != nil {
		t.Fatalf("find the engine's module: %v", err)
	}

	list := exec.CommandContext(t.Context(),
		"go", "list", "-deps", "-test", "-f", "{{.ImportPath}}", "./...")
	list.Dir = strings.TrimSpace(string(root))

	out, err := list.Output()
	if err != nil {
		t.Fatalf("list what the engine reaches: %v", err)
	}

	var extra []string

	for pkg := range strings.FieldsSeq(string(out)) {
		// A test variant is listed as "p [p.test]"; Fields splits it.
		if !strings.HasPrefix(pkg, toolchains) || pkg == engine ||
			strings.HasPrefix(pkg, engine+"/") {
			continue
		}

		extra = append(extra, pkg)
	}

	slices.Sort(extra)

	if extra = slices.Compact(extra); len(extra) > 0 {
		t.Errorf("the engine reaches toolchain packages: %q", extra)
	}
}
