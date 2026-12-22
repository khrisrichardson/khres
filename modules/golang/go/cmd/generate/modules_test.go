// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"golang.org/x/mod/modfile"
)

// workspaceDir and workspaceModule are the engine's directory and module path.
const (
	workspaceDir    = "modules/khrisrichardson/khres/engine"
	workspaceModule = "github.com/khrisrichardson/khres/" + workspaceDir
)

// kustomizeDir and kustomizeModule are another module's directory and path.
const (
	kustomizeDir    = "modules/kubernetes-sigs/kustomize"
	kustomizeModule = "github.com/khrisrichardson/khres/" + kustomizeDir
)

func TestRequired(t *testing.T) {
	paths := map[string]string{
		workspaceModule:            workspaceDir,
		kustomizeModule:            kustomizeDir,
		kustomizeModule + "/pkg/x": kustomizeDir + "/pkg/x",
	}
	got := required([]string{
		"context",
		"dagger/git-validate/internal/dagger",
		workspaceModule + "/git/attributes",
		workspaceModule + "/discovery/directory",
		kustomizeModule + "/pkg/x/y",
		kustomizeModule + "/pkg/krm",
		"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engines",
	}, paths)

	want := []string{
		workspaceModule,
		kustomizeModule,
		kustomizeModule + "/pkg/x",
	}
	if len(got) != len(want) {
		t.Fatalf("required = %q, want %q", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("required = %q, want %q", got, want)
		}
	}
}

func TestStartingGoMod(t *testing.T) {
	mod := startingGoMod("git-validate", "1.27.4", "v1.0.0-beta.31",
		[]string{workspaceModule})

	f, err := modfile.Parse("go.mod", []byte(mod), nil)
	if err != nil {
		t.Fatalf("parse:\n%s\n%v", mod, err)
	}

	if f.Module.Mod.Path != "dagger/git-validate" || f.Go.Version != "1.27.4" {
		t.Errorf("module %q, go %q", f.Module.Mod.Path, f.Go.Version)
	}

	got := map[string]string{}
	for _, r := range f.Require {
		got[r.Mod.Path] = r.Mod.Version
	}

	if got[sdkModule] != "v1.0.0-beta.31" ||
		got[workspaceModule] != unpublished || len(got) != 2 {
		t.Errorf("requires %v", got)
	}
}

func TestModulePaths(t *testing.T) {
	got, err := modulePaths(map[string]string{
		workspaceDir:                   "module " + workspaceModule + "\n",
		"modules/git/git/cmd/validate": "module dagger/git-validate\n",
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || got[workspaceModule] != workspaceDir {
		t.Errorf("modulePaths = %v", got)
	}

	if _, err := modulePaths(map[string]string{"x": "go 1.27\n"}); err == nil {
		t.Error("a go.mod without a module line passed")
	}
}
