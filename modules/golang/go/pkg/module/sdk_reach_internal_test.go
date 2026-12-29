// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A change of what a library requires reaches the SDK code of every module that
// replaces the library, itself or through another: the entrypoint of a module
// lists the go.mod of no library it imports nothing of, though tidying the
// module's own go.mod reads it. A library's Go file reaches the modules whose
// entrypoints take it.
func TestGoSDKReachesRequirements(t *testing.T) {
	const (
		other    = "cmd/other"
		manifest = "/dagger-module.toml"
		goMod    = "/go.mod"
		// library is a module that outsideDir imports a package of, and far one that
		// library replaces in turn and imports nothing of.
		library, far = "pkg", "far"
		toFar        = "\nreplace example.com/far => "
	)

	named := "name = \"m\"\n\n[entrypoint]\nkind = \"dang\"\n" +
		"source = \"./internal/dagger/entrypoint\"\n"
	source := tree.Files{
		model.Config: "[modules.x]\nsource = \"" + outsideDir + "\"\n" +
			"[modules.other]\nsource = \"" + other + "\"\n" +
			"[sdks.go]\nmodule = \"go-sdk\"\n" +
			"[sdks.go.scopes.\"" + outsideDir + "\"]\n[sdks.go.scopes.\"" + other + "\"]\n",
		outsideDir + manifest:               named,
		outsideDir + goMod:                  replacing + toFar + "../../far\n",
		outsideEntry + "/" + entrypointFile: listTaken + ownTaken,
		other + manifest:                    named,
		other + goMod:                       "module other\n",
		other + "/internal/dagger/entrypoint/" + entrypointFile: ownTaken,
		library + goMod: "module example.com/pkg\n" + toFar + "../far\n",
		far + goMod:     "module example.com/far\n",
	}

	for changed, want := range map[string][]string{
		library + goMod:     {other, outsideDir},
		library + "/go.sum": {other, outsideDir},
		far + goMod:         {other, outsideDir},
		far + "/go.sum":     {other, outsideDir},
		library + "/a/a.go": {outsideDir},
		far + "/far.go":     nil,
	} {
		r, ok, err := declarations.Reached(t.Context(), source, "go-sdk/generate", []string{changed})
		if err != nil || !ok {
			t.Fatalf("%s: Reached = %v, %v", changed, ok, err)
		}

		if !slices.Equal(r.Modules, want) {
			t.Errorf("%s reaches %q, want %q", changed, r.Modules, want)
		}
	}
}
