// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package replaces_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/replaces"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// A replace that a repository gives a module by a directory of its own stays, whatever
// module the go.mod there names, and beside a repository's module it takes no second one.
func TestEditsKeepsAnothersReplace(t *testing.T) {
	const app = "module example.com/app\n\ngo 1.26.0\n\nrequire github.com/up/lib v1.2.0\n\n"

	for name, tc := range map[string]struct{ replace, fork string }{
		"a fork of another name": {
			"// Our fork: v1.2.0 loses writes.\nreplace github.com/up/lib => ./forks/lib\n",
			"module github.com/corp/lib\n",
		},
		"a fork of the same name": {
			"// Our fork: v1.2.0 loses writes.\nreplace github.com/up/lib => ./forks/lib\n",
			"module github.com/up/lib\n",
		},
		"a block with a version": {
			"replace (\n\tgithub.com/up/lib => ./forks/lib/\n\texample.com/x => example.com/x v1.1.0\n)\n",
			"module github.com/up/lib\n",
		},
	} {
		edits, err := replaces.Edits(t.Context(), tree.Files{
			"go.mod":           app + tc.replace,
			"main.go":          "package main\n\nimport _ \"github.com/up/lib\"\n",
			"forks/lib/go.mod": tc.fork,
			"forks/lib/lib.go": "package lib\n",
		})
		if err != nil || len(edits) != 0 {
			t.Errorf("%s: Edits = %+v, %v; want none", name, edits, err)
		}
	}
}
