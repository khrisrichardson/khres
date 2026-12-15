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
const toolchains = "github.com/khrisrichardson/khres/toolchains/"

// engine is the import path of the engine's own packages.
const engine = toolchains + "dagger/dagger/pkg"

// reachable are the toolchains' packages the engine may still reach, through
// what it imports or what those import in turn: the seven .golangci.yml's
// engine rule allows it to import, and those they import. depguard checks
// only what a package imports itself, so without this, an allowed package
// could pull in more of a toolchain unseen. Each goes when the rule's does;
// with the rule's list empty, the engine reaches no toolchain through
// anything, and this test goes too. Emptying it is
// https://github.com/khrisrichardson/khres/issues/108.
var reachable = []string{
	toolchains + "golang/go/pkg/golist",
	toolchains + "kptdev/krm-functions-catalog/pkg/krmignore",
	toolchains + "kptdev/krm-functions-catalog/pkg/setters",
	toolchains + "kubernetes-sigs/kustomize/pkg/kustomization",
	toolchains + "kubernetes-sigs/kustomize/pkg/pintransformers",
	toolchains + "siderolabs/omni/pkg/cluster/template",
	toolchains + "siderolabs/talos/pkg/fleet",
	toolchains + "yaml/go-yaml/pkg/inplace",
}

// The engine, with its tests, reaches no toolchain package beyond reachable.
func TestEngineReachesNoMoreToolchains(t *testing.T) {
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
			strings.HasPrefix(pkg, engine+"/") || slices.Contains(reachable, pkg) {
			continue
		}

		extra = append(extra, pkg)
	}

	slices.Sort(extra)

	if extra = slices.Compact(extra); len(extra) > 0 {
		t.Errorf("the engine reaches toolchain packages beyond reachable: %q", extra)
	}
}
