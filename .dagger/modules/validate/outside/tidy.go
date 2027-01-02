// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outside

import (
	_ "embed"

	"golang.org/x/tools/txtar"
)

// tidy is a repository's files, in one, since Go embeds no directory with a go.mod.
//
//go:embed tidy.txtar
var tidy []byte

// Tidy returns the files of a repository where all is in order, so that each check passes
// that has something to judge there. It has the shapes that a check is easily written
// without: one Go module at its root, which is a library with no test, a pin of a release's
// file and none of an image, and a package-lock.json of development dependencies alone.
func Tidy() []txtar.File { return txtar.Parse(tidy).Files }

// judgesNothing has the checks that have nothing to judge in Tidy and say so, each by its
// module's name and its own, with what they would need there.
var judgesNothing = map[string]string{
	"betterleaks-validate commits":                       aHistory,
	"betterleaks-validate history":                       aHistory,
	"commitlint-validate commits":                        aHistory,
	"conventionalcommits-org-validate commits":           aHistory,
	"conventionalcommits-org-validate dagger-interfaces": aHistory,
	"dagger-validate flags":                              "a tool module's record",
	"exp-validate exported-api":                          aHistory,
	"go-licenses-validate modules/licenses":              aSetting,
	"go-validate directives":                             "a module that another requires",
	"go-validate local-paths":                            aHistory,
	"go-validate modules/test":                           "a test",
	"grype-validate images/vulnerabilities":              aTransformer,
	"importvet-validate imports":                         "a rule about imports",
	"krm-functions-catalog-validate keys":                aTransformer,
	"krm-functions-catalog-validate setters":             aTransformer,
	"krm-functions-catalog-validate values":              aTransformer,
	"kustomize-validate base-patches":                    aKustomization,
	"kustomize-validate functions/reproducible":          aTransformer,
	"kustomize-validate roots/build":                     aKustomization,
	"omni-validate templates":                            aCluster,
	"pins advisories-age":                                advisoriesOfToday,
	"pins advisories-edited":                             advisoriesOfToday,
	"pins held-fixes":                                    advisoriesOfToday,
	"talos-validate clusters/boot":                       aCluster,
	"talos-validate clusters/config":                     aCluster,
	"talos-validate clusters/next":                       aCluster,
	"talos-validate fleets/config":                       aCluster,
	"talos-validate fleets/next":                         aCluster,
	"talos-validate patches":                             aCluster,
	"talos-validate ports":                               aCluster,
	"talos-validate releases":                            aCluster,
	"tools-validate unreachable":                         "a program or a test",
	"vuln-validate accepted-binaries":                    "a statement that accepts a vulnerability",
	"vuln-validate packages":                             "a Wolfi package",
}

const (
	// aHistory is what a check needs that reads commits: Outside's workspaces have none.
	aHistory = "a Git history"
	// aTransformer is what one needs that runs or reads what KRM functions are pinned.
	aTransformer = "a Transformer"
	// aKustomization is what one needs that builds them.
	aKustomization = "a kustomization"
	// aCluster is what one needs that reads what Talos or Omni is told.
	aCluster = "a Talos cluster"
	// advisoriesOfToday is what one needs that refuses older ones, so none can be planted.
	advisoriesOfToday = "an advisories.json of the last days"
)
