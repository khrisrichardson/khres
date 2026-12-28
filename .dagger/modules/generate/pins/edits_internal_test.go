// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

// The files of a module that TestEdits's workspaces hold.
const (
	wolfiEnv = wolfiDir + "/env.yaml"
	basePin  = "BASE: latest@" + assetDigest + " # pin: pkg:oci/wolfi-base?repository_url=" +
		wolfios.BaseSetter + " # kpt-set: ${" + wolfios.BaseSetter + "}\n"
	aEnv     = "a/env.yaml"
	aGoFile  = "a/go.mod"
	aPinned  = "a/pinned.go"
	aModFile = "a/dagger-module.toml"
	aGoMod   = "module dagger/a\n"
	aModule  = "name = \"a\"\n"
)

// goPins is the pinned.go of a module that pins two Wolfi packages and an npm one.
const goPins = "package main\n\nconst (\n" +
	"\tnodePin = \"26.15.1-r0\" // pin: pkg:apk/wolfi/nodejs-26\n" +
	"\tgitPin = \"2.52.0-r0\" // pin: pkg:apk/wolfi/git\n" +
	"\tprettierPin = \"3.10.3\" // pin: pkg:npm/prettier\n)\n"

// Edits writes the pins of each Go module that has an env.yaml, and the lock of each
// that is a Dagger module too and does not provide wolfi-base; from any other it removes one.
func TestEdits(t *testing.T) {
	edits, err := Edits(t.Context(), tree.Files{
		wolfiEnv:                         basePin,
		wolfiDir + "/go.mod":             "module dagger/wolfi\n",
		wolfiDir + "/dagger-module.toml": "name = \"wolfi\"\n",

		"both/env.yaml": gitPin + "\n", "both/go.mod": aGoMod, "both/dagger-module.toml": aModule,
		"library/env.yaml": gitPin + "\n", "library/go.mod": aGoMod,
		"neither/env.yaml": gitPin + "\n",

		"pinned/pinned.go": goPins, "pinned/go.mod": aGoMod, "pinned/dagger-module.toml": aModule,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := edits.Valid(); err != nil {
		t.Error(err)
	}

	var got []string

	for _, e := range edits {
		if e.Removed {
			got = append(got, "remove "+e.Path)
		} else {
			got = append(got, "write "+e.Path)
		}

		if e.Removed != (e.Contents == "") {
			t.Errorf("%s: removed %t, contents %q", e.Path, e.Removed, e.Contents)
		}
	}

	want := []string{
		"write both/pins.gen.go", "write both/lock.gen.go",
		"write library/pins.gen.go", "remove library/lock.gen.go",
		"write " + wolfiDir + "/pins.gen.go", "remove " + wolfiDir + "/lock.gen.go",
		"remove pinned/pins.gen.go", "write pinned/lock.gen.go",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Edits = %q, want %q", got, want)
	}
}

// The lock.gen.go of the module that pins wolfi-base in Go lists its Wolfi packages and
// nothing else, since that module locks them itself.
func TestEditsBase(t *testing.T) {
	const pins = "package main\n\nconst (\n" +
		"\tbasePin = \"latest@" + assetDigest + "\" // pin: pkg:oci/wolfi-base?repository_url=" +
		wolfios.BaseSetter + "\n\tbuildPin = \"1-r11\" // pin: pkg:apk/wolfi/build-base\n)\n"

	edits, err := Edits(t.Context(), tree.Files{
		aPinned: pins, aGoFile: aGoMod, aModFile: aModule,
	})
	if err != nil || len(edits) != 2 {
		t.Fatalf("Edits = %v, %v, want pins.gen.go removed and lock.gen.go written", edits, err)
	}

	_, code, _ := strings.Cut(edits[1].Contents, "\npackage main\n")

	const want = "\n// wolfiPackages are the Wolfi packages pinned.go pins, as apk add takes them,\n" +
		"// name=version, sorted by name.\nvar wolfiPackages = []string{\n" +
		"\t\"build-base=\" + buildPin,\n}\n"
	if code != want {
		t.Errorf("lock.gen.go of the module that pins wolfi-base:\n%s\nwant:\n%s", code, want)
	}
}

// The lock.gen.go of a module with a tool.yaml, and of no other, lists the release assets
// it pins.
func TestEditsAssets(t *testing.T) {
	const pin = "package main\n\nconst aPin = \"v1@" + assetDigest +
		"\" // pin: pkg:github/a/b?file_name=b-linux-amd64\n"

	files := tree.Files{aPinned: pin, aGoFile: aGoMod, aModFile: aModule}

	for _, isTool := range []bool{false, true} {
		if isTool {
			files["a/tool.yaml"] = "install:\n  release: {}\n"
		}

		edits, err := Edits(t.Context(), files)
		if err != nil || len(edits) != 2 {
			t.Fatalf("Edits = %v, %v, want pins.gen.go removed and lock.gen.go written", edits, err)
		}

		if strings.Contains(edits[1].Contents, `"b-linux-amd64": aPin`) != isTool {
			t.Errorf("lock.gen.go of a tool module, %t:\n%s", isTool, edits[1].Contents)
		}
	}
}

// Edits fails when two modules pin wolfi-base, since either may be the one the
// locks derive from, and on an env.yaml or a manifest it cannot read.
func TestEditsFails(t *testing.T) {
	for name, files := range map[string]tree.Files{
		"two modules pin wolfi-base": {aEnv: basePin, "b/env.yaml": basePin},
		"a setter writes two values": {aGoFile: aGoMod, aEnv: gitPin + "\n" +
			"OTHER: 2.53.0-r0 # pin: pkg:apk/wolfi/git" +
			" # kpt-set: ${https://packages.wolfi.dev/os?name=git}\n"},
		"a module pins its tools in both forms": {
			aGoFile: aGoMod, aEnv: gitPin + "\n", aPinned: goPins,
		},
		"a marker cannot be read": {aGoFile: aGoMod, aEnv: "GIT: 2 # pin: git\n"},
		"a manifest names no module": {
			aGoFile: aGoMod, aEnv: "", aModFile: "other = 1\n",
		},
	} {
		if edits, err := Edits(t.Context(), files); err == nil {
			t.Errorf("%s: Edits = %v, want an error", name, edits)
		}
	}
}
