// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"

	"dagger/kustomize-validate/internal/dagger/clients/kustomize"
)

// The checks that Planted controls, by DAG link.
const (
	buildCheck        = "dag://#KustomizeValidateKustomization.build"
	basePatchesCheck  = "dag://#KustomizeValidate.basePatches"
	reproducibleCheck = "dag://#KustomizeValidateKrmFunction.reproducible"
)

// The directories of a planted workspace.
const (
	plantedRoot     = "root"
	plantedBase     = "base"
	plantedFunction = "function"
	// kustomizationName is the name of each planted kustomization file.
	kustomizationName = "/kustomization.yaml"
)

const (
	// configMap is the one resource of a planted kustomization.
	configMap = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: planted\n"
	// present and absent are the names a planted patch targets: that of configMap,
	// and one no resource has.
	present = "planted"
	absent  = "absent"
	// dependency is the one module a planted function builds with, a small one, since
	// its image holds the licenses of what it builds with and so needs one.
	dependency        = "github.com/pkg/errors"
	dependencyVersion = "v0.9.1"
	// unchangedPatch is the rule of a patch that changes nothing.
	unchangedPatch = "patch-changes-nothing"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of kustomize or Go that builds another way could have a check compare
// nothing, which reads as kustomizations and functions with no problem. So this
// runs each check, on the pinned kustomize and Go, over planted workspaces: one it
// must report, one it must pass, and one that must end could not run. It does not
// read the workspace.
//
// No source makes Go build two different binaries, so what Reproducible must
// report is planted in its builds: those of two functions, given as two builds of
// one.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (k *KustomizeValidate) Planted(ctx context.Context) error {
	version, err := module.Version(ctx)

	return control.Check(ctx, "kustomize-validate planted", version, err, k.controls()...)
}

// controls returns the controls of each check of this module.
func (*KustomizeValidate) controls() []control.Control {
	const none = "a workspace with no kustomization"

	// Only what is planted decides, so a caller's settings take no part.
	k := New(nil)

	return []control.Control{
		{
			Check: buildCheck, Input: "a patch whose target selects nothing",
			Want: outcome.Findings, At: plantedRoot + kustomizationName, Says: unchangedPatch,
			Run: k.onRoot(plantedRoot, patched(plantedRoot, absent)),
		},
		{
			Check: buildCheck, Input: "a patch that changes its target",
			Want: outcome.Clean, At: plantedRoot,
			Run: k.onRoot(plantedRoot, patched(plantedRoot, present)),
		},
		{
			Check: buildCheck, Input: none,
			Want: outcome.CouldNotRun, Says: "found nothing",
			Run: k.onRoot(collection.Nothing, core.NewDirectory().WithNewFile("planted.txt", "")),
		},
		{
			Check: basePatchesCheck, Input: "a base's patch whose target selects nothing",
			Want: outcome.Findings, At: plantedBase + kustomizationName, Says: unchangedPatch,
			Run: k.onBases(based(patched(plantedBase, absent), "")),
		},
		{
			Check: basePatchesCheck, Input: "a base's patch that changes its target",
			Want: outcome.Clean, At: plantedRoot,
			Run: k.onBases(based(patched(plantedBase, present), "")),
		},
		{
			Check: basePatchesCheck, Input: "a root that kustomize rejects",
			Want: outcome.CouldNotRun, Says: "cannot be judged",
			Run: k.onBases(based(patched(plantedBase, present), "- missing.yaml\n")),
		},
		{
			Check: reproducibleCheck, Input: "two builds that differ",
			Want: outcome.Findings, At: plantedFunction, Says: "binary-differs",
			Run: differing,
		},
		{
			Check: reproducibleCheck, Input: "a function that builds the same twice",
			Want: outcome.Clean, At: plantedFunction,
			Run: k.onFunction(program("planted")),
		},
		{
			Check: reproducibleCheck, Input: "a function that does not compile",
			Want: outcome.CouldNotRun, Says: plantedFunction,
			Run: k.onFunction(program("planted") + "\nfunc main() {}\n"),
		},
	}
}

// onRoot returns a run of Build on the root kustomization in root of dir.
func (k *KustomizeValidate) onRoot(
	root string, dir *core.Directory,
) func(context.Context) error {
	return func(ctx context.Context) error {
		roots, err := k.Roots(ctx, dir.AsWorkspace())
		if err != nil {
			return err
		}

		kustomization, err := roots.Kustomization(ctx, root)
		if err != nil {
			return err
		}

		return kustomization.Build(ctx)
	}
}

// onBases returns a run of BasePatches on dir.
func (k *KustomizeValidate) onBases(dir *core.Directory) func(context.Context) error {
	return func(ctx context.Context) error { return k.BasePatches(ctx, dir.AsWorkspace()) }
}

// onFunction returns a run of Reproducible on the planted function whose main
// package is source.
func (k *KustomizeValidate) onFunction(source string) func(context.Context) error {
	return func(ctx context.Context) error {
		functions, err := k.Functions(ctx, functionOf(source).AsWorkspace())
		if err != nil {
			return err
		}

		f, err := functions.KrmFunction(ctx, plantedFunction)
		if err != nil {
			return err
		}

		return f.Reproducible(ctx)
	}
}

// differing is a run of what Reproducible judges with, on the builds of two
// functions that print different text, as two builds of one.
func differing(ctx context.Context) error {
	return checkReceipt(ctx, reproducible, nil, nil,
		func(ctx context.Context, _ *core.Directory, run *sarif.Run) error {
			both := builds{root: plantedFunction}

			for _, text := range []string{"one", "another"} {
				found, err := kustomize.New().Functions(ctx, functionOf(program(text)))
				if err != nil {
					return err
				}

				if len(found) != 1 {
					return fmt.Errorf("%d functions are planted, not one", len(found))
				}

				built, err := buildTwice(ctx, &found[0], plantedFunction)
				if err != nil {
					return err
				}

				both.binaries = append(both.binaries, built.binaries[0])
				both.images = append(both.images, built.images[0])
			}

			return judge(run, both)
		})
}

// patched returns a kustomization of configMap in dir, with a patch that targets the
// resource named target.
func patched(dir, target string) *core.Directory {
	return core.NewDirectory().
		WithNewFile(dir+"/resource.yaml", configMap).
		WithNewFile(dir+kustomizationName, "resources:\n- resource.yaml\npatches:\n"+
			"- target:\n    kind: ConfigMap\n    name: "+target+"\n  patch: |-\n"+
			"    - op: add\n      path: /data\n      value: {planted: \"true\"}\n")
}

// based returns dir with a root kustomization that builds on its base and lists
// more resources.
func based(dir *core.Directory, more string) *core.Directory {
	return dir.WithNewFile(plantedRoot+kustomizationName,
		"resources:\n- ../"+plantedBase+"\n"+more)
}

// program returns the main package of a KRM function that prints text.
func program(text string) string {
	// REUSE-IgnoreStart
	return "// SPDX-License-Identifier: Apache-2.0\n\n" +
		"// Package main is planted.\npackage main\n\nimport (\n\t\"" +
		dependency + "\"\n\n\t_ \"" + function.Framework + "\"\n)\n\n" +
		"func main() { println(errors.New(\"" + text + "\").Error()) }\n"
	// REUSE-IgnoreEnd
}

// functionOf returns a KRM function whose main package is source. Importing the
// framework is what makes it one, and it replaces that with an empty package, so
// building it downloads only its dependency.
func functionOf(source string) *core.Directory {
	const framework = "sigs.k8s.io/kustomize/kyaml"

	return core.NewDirectory().
		WithNewFile(plantedFunction+"/main.go", source).
		WithNewFile(plantedFunction+"/go.mod",
			"module github.com/example/planted/"+plantedFunction+"\n\ngo 1.24\n\n"+
				"require "+framework+" v0.0.0\n\nrequire "+dependency+" "+dependencyVersion+
				"\n\nreplace "+framework+" => ../kyaml\n").
		WithNewFile(plantedFunction+"/go.sum",
			dependency+" "+dependencyVersion+" h1:FEBLx1zS214owpjy7qsBeixbURkuhQAwrK5UwLGTwt4=\n"+
				dependency+" "+dependencyVersion+"/go.mod h1:bwawxfHBFNV+L2hUp1rHADufV3IMtnDRdf1r5NINEl0=\n").
		WithNewFile("kyaml/go.mod", "module "+framework+"\n\ngo 1.24\n").
		WithNewFile("kyaml/fn/framework/framework.go",
			"// Package framework is planted.\npackage framework\n")
}
