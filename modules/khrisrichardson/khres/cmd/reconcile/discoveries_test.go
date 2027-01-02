// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/davidanson/markdownlint-cli2/pkg/markdown"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/module"
	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/prebuilt"
	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/discoverytest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/builds"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/kustomization"
	"github.com/khrisrichardson/khres/modules/mvdan/sh/pkg/script"
	"github.com/khrisrichardson/khres/modules/rhysd/actionlint/pkg/action"
	"github.com/khrisrichardson/khres/modules/rhysd/actionlint/pkg/workflow"
	"github.com/khrisrichardson/khres/modules/siderolabs/omni/pkg/cluster/template"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"
)

const (
	// aside is a file that no Discovery finds but as Markdown, and readme its contents.
	aside  = "README.md"
	readme = "# A\n"
	// attributesFile says which files are generated.
	attributesFile = ".gitattributes"
	// pinnedFile is a Go file that pins something, and nothing a JSON file that says nothing.
	pinnedFile = "[slug]/pinned.go"
	nothing    = "{}\n"
)

// trees returns, by stand-in, files that exercise every rule of the Discovery registered for
// it. They lie in directories such as [slug], whose path means another as a pattern.
func trees() map[string]tree.Files {
	return map[string]tree.Files{
		markdown.Files: plantedMarkdown(),

		module.Embeds:   plantedGo(),
		module.Compiled: plantedGo(),
		module.Files:    plantedGo(),
		module.Packages: plantedGo(),
		module.Tests:    plantedGo(),

		prebuilt.Packages: plantedPrebuilt(),

		vex.Documents:         plantedVEX(),
		vex.OptionalDocuments: plantedVEX(),

		builds.FromSource: plantedBuilds(),
		builds.OnHost:     plantedBuilds(),

		pins.Files:           plantedPins(),
		pins.MarkedFiles:     plantedPins(),
		pins.UnreadFiles:     plantedPins(),
		pins.Transformers:    plantedPins(),
		pins.FunctionSources: plantedPins(),

		function.Directories: plantedFunctions(),

		kustomization.BuiltElsewhere: plantedKustomizations(),
		kustomization.References:     plantedKustomizations(),
		kustomization.Roots:          plantedKustomizations(),

		script.Patterns: plantedScripts(),
		script.Files:    plantedScripts(),

		action.Files: plantedActions(),

		workflow.Files: plantedWorkflows(),

		template.Files:     plantedTemplates(),
		template.Templates: plantedTemplates(),

		fleet.Files: plantedFleets(),
		fleet.Roots: plantedFleets(),
	}
}

// TestDiscoveries holds every Discovery and collection this module reads a declaration of to
// the rules a plan rests on. One with nothing planted for it here fails, so none of this
// repository's is left unjudged. Each is judged here, not beside its own code: Dagger's SDK
// tidies a module with the tests of what it imports, so every module that uses one would have
// to import the judge as well.
func TestDiscoveries(t *testing.T) {
	t.Parallel()

	all := trees()

	for _, d := range discovery.Registered() {
		files, ok := all[d.StandsIn]
		if !ok {
			t.Errorf("%s is registered, and has nothing planted for it", d.StandsIn)

			continue
		}

		if err := discoverytest.Test(t.Context(), d.StandsIn, files); err != nil {
			t.Error(err)
		}
	}
}

// plantedMarkdown returns Markdown, one file of it generated.
func plantedMarkdown() tree.Files {
	return tree.Files{
		aside: readme, "[slug]/a.md": "# B\n", "made.md": "# C\n",
		attributesFile: "made.md linguist-generated\n", "main.go": "package main\n",
	}
}

// plantedGo returns Go modules. One embeds a file, is built from assembly and imports the other.
func plantedGo() tree.Files {
	return tree.Files{
		"[slug]/go.mod": "module example.com/app\n\nrequire example.com/lib v0.0.0\n\n" +
			"replace example.com/lib => \"../[lib]\"\n",
		"[slug]/go.sum": "",
		"[slug]/app.go": "package app\n\nimport (\n\t_ \"embed\"\n\n\t_ \"example.com/lib\"\n)\n\n" +
			"//go:embed page.html\nvar page string\n",
		"[slug]/page.html":   "<p>",
		"[slug]/app.s":       "// Nothing.\n",
		"[slug]/app_test.go": "package app\n",
		"[slug]/testdata/in": "1",
		"[lib]/go.mod":       "module example.com/lib\n",
		"[lib]/lib.go":       "package lib\n",
		"[lib]/README.md":    "# Lib\n",
		"c/no.c":             "",
		"dagger.toml":        "",
		"docs/README.md":     "# Docs\n",
	}
}

// plantedPrebuilt returns files that pin a prebuilt package.
func plantedPrebuilt() tree.Files {
	return tree.Files{
		"env.yaml": "GIT: 2.1-r0 # pin: pkg:apk/wolfi/git\n",
		pinnedFile: "package b\n\nconst git = \"2.2-r0\" // pin: pkg:apk/wolfi/git\n",
		aside:      readme,
	}
}

// plantedVEX returns OpenVEX documents beside other JSON.
func plantedVEX() tree.Files {
	return tree.Files{
		"accepted.json":        "{\n  \"@context\": \"https://openvex.dev/ns/v0.2.0\"\n}\n",
		"[slug]/accepted.json": "{\n  \"@context\": \"https://openvex.dev/ns/v0.2.0\"\n}\n",
		"other.json":           nothing,
		aside:                  readme,
	}
}

// plantedBuilds returns records of tools, one built from source and one packaged.
func plantedBuilds() tree.Files {
	const record = "cli:\n  repo: example.com/widget\n  pkg: .\n" +
		"framework:\n  cobra:\n    depth: 1\ninstall:\n"

	const pinned = "package main\n"

	return tree.Files{
		"[slug]/tool.yaml":        record + "  source:\n    module: .\n    main: .\n",
		pinnedFile:                pinned,
		"[slug]/widget.lock.json": nothing,
		"packaged/tool.yaml":      record + "  wolfi:\n    apk: widget\n    binPath: /usr/bin/widget\n",
		"packaged/pinned.go":      pinned,
		"other/pinned.go":         pinned,
		"other/a.lock.json":       nothing,
		aside:                     readme,
	}
}

// plantedPins returns pins of each kind, some that .krmignore leaves out, and a function that a
// library makes one.
func plantedPins() tree.Files {
	return tree.Files{
		".krmignore":       "ignored\n",
		"env.yaml":         "A: v1 # kpt-set: ${https://github.com/o/r}\n",
		"ignored/env.yaml": "A: v1 # kpt-set: ${https://github.com/o/r}\n",
		"[slug]/env.yaml": "A: v1 # kpt-set: ${https://github.com/o/r}\n" +
			"B: v1.0.0 # pin: pkg:github/o/t\n",
		pinnedFile:           "package a\n\nconst b = \"v1.0.0\" // pin: pkg:github/o/t\n",
		"ignored/pinned.lua": "local b = \"v1.0.0\" -- pin: pkg:github/o/t\n",
		"[slug]/pinned.lua":  "local b = \"v1.0.0\" -- pin: pkg:github/o/t\n",

		"lib/go.mod":   "module example.com/lib\n",
		"lib/fn/fn.go": "package fn\n\nimport _ \"" + function.Framework + "\"\n",
		"lib/fn/fn.s":  "// Nothing.\n",

		"[fn]/go.mod": "module example.com/pin\n\nreplace example.com/lib => ../lib\n",
		"[fn]/config/types.go": "package config\n\nimport _ \"embed\"\n\n" +
			"//go:embed crd.yaml notes.txt\nvar crd string\n",
		"[fn]/config/crd.yaml":  "kind: CustomResourceDefinition\nspec:\n  group: pin.example.com\n",
		"[fn]/config/notes.txt": "1",
		"[fn]/run/main.go": "package main\n\nimport (\n\t_ \"example.com/lib/fn\"\n" +
			"\t_ \"example.com/pin/config\"\n)\n",
		aside: readme,
	}
}

// plantedFunctions returns the Go module of a KRM function.
func plantedFunctions() tree.Files {
	return tree.Files{
		"[slug]/go.mod":          "module example.com/a\n",
		"[slug]/config/types.go": "package config\n\n//go:embed crd.yaml\nvar crd string\n",
		"[slug]/config/crd.yaml": "kind: CustomResourceDefinition\nspec:\n  group: a.example.com\n",
		"[slug]/run/main.go": "package main\n\nimport (\n\t_ \"example.com/a/config\"\n\t_ \"" +
			function.Framework + "\"\n)\n",
		aside: readme,
	}
}

// plantedKustomizations returns kustomizations, one of them built elsewhere.
func plantedKustomizations() tree.Files {
	const (
		naming   = "resources:\n- a.yaml\n"
		resource = "kind: A\n"
	)

	return tree.Files{
		"dagger.toml": "[modules.kustomize-validate]\n" +
			"source = \"modules/kubernetes-sigs/kustomize/cmd/validate\"\n\n" +
			"[modules.kustomize-validate.settings]\nbuiltElsewhere = [\"[fleet]\"]\n",
		"[fleet]/kustomization.yaml": naming,
		"[fleet]/a.yaml":             resource,
		"[slug]/kustomization.yaml":  "resources:\n- ../base\n- ../[shared]/a.yaml\n",
		"[slug]/notes.txt":           "1",
		"[shared]/a.yaml":            resource,
		"base/kustomization.yaml":    naming,
		"base/a.yaml":                resource,
		aside:                        readme,
	}
}

// plantedScripts returns shell scripts, one of them generated.
func plantedScripts() tree.Files {
	return tree.Files{
		"a.sh": "echo a\n", "[slug]/run": "#!/bin/bash\necho a\n", "made": "#!/bin/sh\n",
		attributesFile: "made linguist-generated\n", aside: readme,
	}
}

// plantedActions returns actions, one of them composite.
func plantedActions() tree.Files {
	return tree.Files{
		"[slug]/action.yml": "runs:\n  using: composite\n  steps: []\n",
		"a/action.yaml":     "runs:\n  using: node24\n",
		aside:               readme,
	}
}

// plantedWorkflows returns a workflow that calls another.
func plantedWorkflows() tree.Files {
	return tree.Files{
		".github/workflows/[slug].yaml": "jobs:\n  a:\n    uses: ./.github/workflows/[b].yml\n",
		".github/workflows/[b].yml":     "on: workflow_call\n",
		aside:                           readme,
	}
}

// plantedTemplates returns cluster templates, one of them generated, and the patches one names.
func plantedTemplates() tree.Files {
	return tree.Files{
		"[slug]/a.yaml": "kind: Cluster\nname: a\npatches:\n- file: ../[patches]/time.yaml\n" +
			"- file: ../[patches]/disk.txt\n",
		"[patches]/time.yaml": "kind: TimeSyncConfig\n",
		"[patches]/disk.txt":  "kind: UserVolumeConfig\n",
		"made.yaml":           "kind: Cluster\nname: b\n",
		attributesFile:        "made.yaml linguist-generated\n",
		aside:                 readme,
	}
}

// plantedFleets returns a Talos fleet, and a document its node reaches elsewhere.
func plantedFleets() tree.Files {
	return tree.Files{
		"[fleet]/nodes/worker/w1/kustomization.yaml": "resources:\n- role.yaml\n" +
			"- ../../../../[shared]\n",
		"[fleet]/nodes/worker/w1/role.yaml": "version: v1alpha1\nmachine:\n  type: worker\n",
		"[fleet]/notes.txt":                 "1",
		"[shared]/kustomization.yaml":       "resources:\n- time.yaml\n",
		"[shared]/time.yaml": "apiVersion: v1alpha1\nkind: TimeSyncConfig\n" +
			"enabled: true\n",
		aside: readme,
	}
}
