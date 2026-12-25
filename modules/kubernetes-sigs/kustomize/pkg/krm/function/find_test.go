// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package function_test

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"
)

// crd returns a CustomResourceDefinition of group, which a config API embeds.
func crd(group string) string {
	return "apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\n" +
		"spec:\n  group: " + group + "\n"
}

// source is a tree with two functions that serve a config API, each kept
// where no convention puts it, one reaching the framework through a library
// and the other reaching another's config API too; a Dagger module that a
// function would be; a function whose config API only its test imports, so it
// serves none, as a formatter does; and a program that only names the
// framework's import path.
var source = tree.Files{
	"lib/go.mod":        "module example.com/lib\n",
	"lib/run/run.go":    "package run\n\nimport _ \"" + function.Framework + "\"\n",
	"lib/run/x_test.go": "package run\n",

	"a/go.mod":          "module example.com/a\n",
	"a/config/types.go": "package config\n\n//go:embed a.yaml\nvar crd string\n",
	"a/config/a.yaml":   crd("a.example.com"),
	"a/tool/main.go": "package main\n\nimport (\n\t_ \"example.com/a/config\"\n" +
		"\t_ \"example.com/lib/run\"\n)\n",
	"a/check/main.go": "package main\n\nimport (\n\t_ \"example.com/a/config\"\n" +
		"\t_ \"example.com/lib/run\"\n)\n",
	"a/check/dagger-module.toml": "",

	"b/go.mod":          "module example.com/b/v2\n",
	"b/api/v3/types.go": "package v3\n\n//go:embed *.yaml b.yaml\nvar crd string\n",
	"b/api/v3/b.yaml":   "kind: Other\n---\n" + crd("b.example.com"),
	"b/fn/main.go": "package main\n\nimport (\n\t_ \"example.com/a/config\"\n" +
		"\t_ \"example.com/b/v2/api/v3\"\n\t_ \"" + function.Framework + "\"\n)\n",

	"d/go.mod":          "module example.com/d\n",
	"d/api/embed.go":    "package api\n\n//go:embed `v1/d.yaml`\nvar crd string\n",
	"d/api/near.go":     "package api\n\n//go:embed v1/d.yaml.txt x-v1/d.yaml\nvar s string\n",
	"d/api/v1/types.go": "package v1\n",
	"d/api/v1/d.yaml":   crd("d.example.com"),
	"d/fn/main.go": "package main\n\nimport (\n\t_ \"example.com/d/api\"\n" +
		"\t_ \"example.com/d/api/v1\"\n\t_ \"" + function.Framework + "\"\n)\n",
	"e/go.mod": "module example.com/e\n",
	"e/fn/main.go": "package main\n\nimport (\n\t_ \"example.com/d/api/v1\"\n" +
		"\t_ \"" + function.Framework + "\"\n)\n",

	"c/go.mod":       "module example.com/c\n",
	"c/main.go":      "package main\n\nimport fw \"" + function.Framework + "\" // formats\n",
	"c/main_test.go": "package main\n\nimport _ \"example.com/a/config\"\n",

	"m/go.mod":         "module example.com/m\n",
	"m/names/names.go": "package names\n\nconst Framework = \"" + function.Framework + "\"\n",
	"m/cmd/main.go":    "package main\n\nimport _ \"example.com/m/names\"\n",
}

func TestFind(t *testing.T) {
	t.Parallel()

	found, err := function.Find(t.Context(), source)
	require.NoError(t, err)
	require.Equal(t, []function.Function{
		{
			Path: "example.com/a", Module: "a", Main: "a/tool", API: "a/config",
			Group: "a.example.com",
		},
		{
			Path: "example.com/b/v2", Module: "b", Main: "b/fn", API: "b/api/v3",
			Group: "b.example.com",
		},
		{Path: "example.com/c", Module: "c", Main: "c"},
		{
			Path: "example.com/d", Module: "d", Main: "d/fn", API: "d/api/v1",
			Group: "d.example.com",
		},
		{Path: "example.com/e", Module: "e", Main: "e/fn"},
	}, found)
}

// A definition that packages in its directory and above it both embed is one API, one
// embedded from another Go module is none, and one that only a like-named file's embed
// mentions is none.
func TestFindEmbeddedAbove(t *testing.T) {
	t.Parallel()

	api := func(changes tree.Files) string {
		files := tree.Files{}
		maps.Copy(files, source)
		maps.Copy(files, changes)

		found, err := function.Find(t.Context(), files)
		require.NoError(t, err)

		for _, f := range found {
			if f.Module == "d" {
				return f.API
			}
		}

		return "no function"
	}

	require.Equal(t, "d/api/v1", api(tree.Files{
		"d/api/v1/types.go": "package v1\n\n//go:embed d.yaml\nvar crd string\n",
	}))
	require.Empty(t, api(tree.Files{"d/api/embed.go": "package api\n"}))
	require.Empty(t, api(tree.Files{"d/api/v1/go.mod": "module example.com/d/api/v1\n"}))
}

// Directories finds the directory of each function's Go module, and fails as Find does.
func TestDirectories(t *testing.T) {
	t.Parallel()

	found, err := discovery.Discover(t.Context(), source, []string{function.Directories})
	require.NoError(t, err)
	require.Equal(t, map[string][]string{function.Directories: {"a", "b", "c", "d", "e"}}, found)

	broken := maps.Clone(source)
	broken["a/other/main.go"] = broken["a/tool/main.go"]

	_, err = discovery.Discover(t.Context(), broken, []string{function.Directories})
	require.ErrorContains(t, err, "more than one KRM function")
}

func TestFindTwoInAModule(t *testing.T) {
	t.Parallel()

	files := tree.Files{}
	maps.Copy(files, source)

	files["a/other/main.go"] = files["a/tool/main.go"]

	_, err := function.Find(t.Context(), files)
	require.ErrorContains(t, err, "module example.com/a holds more than one KRM function")
}
