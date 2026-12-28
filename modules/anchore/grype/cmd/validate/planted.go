// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/function"

	"dagger/grype-validate/internal/dagger/clients/grype"
)

// vulnerabilitiesCheck is the check that Planted controls, by DAG link.
const vulnerabilitiesCheck = "dag://#GrypeValidateImage.vulnerabilities"

const (
	// plantedFunction is the directory of the planted KRM function.
	plantedFunction = "function"
	// vulnerable is a module at a release with a known vulnerability, and a fix in a
	// later one, that a call to its ParseAcceptLanguage reaches. It never moves: that
	// is what is planted. advisory is grype's rule for it.
	vulnerable        = "golang.org/x/text"
	vulnerableVersion = "v0.3.7"
	advisory          = "GHSA-69ch-w2m2-3vjp-" + vulnerable
	// scanned is where grype says it found it, a path in the image. The check names
	// the image itself as what was scanned, not where.
	scanned = "image.tar/"
	// unpinned is a database that names no digest.
	unpinned = "https://example.com/planted.tar.zst"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A release of grype, Syft or govulncheck that names packages another way could
// have the check match nothing, which reads as images with no vulnerability. So
// this runs it, on the pinned tools and grype's newest database, over the images
// of planted KRM functions, both built with a vulnerable module: one that reaches
// the vulnerability, one that never does, and that one scanned with a database that
// names no digest, which must end could not run. It does not read the workspace or
// the database setting.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
// +cache="24h"
func (*GrypeValidate) Planted(ctx context.Context) error {
	version, err := grype.New().Pinned(ctx)

	return control.Check(ctx, "grype-validate planted", version, err, controls()...)
}

// controls returns the controls of each check of this module.
func controls() []control.Control {
	reaching := functionOf("language.ParseAcceptLanguage(os.Args[0])")
	unreaching := functionOf("language.Parse(os.Args[0])")

	return []control.Control{
		{
			Check: vulnerabilitiesCheck, Input: "a function that reaches a vulnerability",
			Want: outcome.Findings, At: scanned, Says: advisory,
			Run: scanning("", reaching),
		},
		{
			Check: vulnerabilitiesCheck, Input: "a function that never reaches it",
			Want: outcome.Clean, At: plantedFunction,
			Run: scanning("", unreaching),
		},
		{
			Check: vulnerabilitiesCheck, Input: "a database with no digest",
			Want: outcome.CouldNotRun, Says: errUnpinned.Error(),
			Run: scanning(unpinned, unreaching),
		},
	}
}

// scanning returns a run of Vulnerabilities, with database, on the image of the
// planted function of dir.
func scanning(database string, dir *core.Directory) func(context.Context) error {
	return func(ctx context.Context) error {
		images, err := New(database).Images(ctx, dir.AsWorkspace())
		if err != nil {
			return err
		}

		image, err := images.Image(ctx, plantedFunction)
		if err != nil {
			return err
		}

		return image.Vulnerabilities(ctx)
	}
}

// functionOf returns a KRM function that builds with the vulnerable module and makes
// call to it. Importing the framework is what makes it one, and it replaces that with
// an empty package.
func functionOf(call string) *core.Directory {
	const framework = "sigs.k8s.io/kustomize/kyaml"

	// REUSE-IgnoreStart
	return core.NewDirectory().
		WithNewFile(plantedFunction+"/main.go", "// SPDX-License-Identifier: Apache-2.0\n\n"+
			"// Package main is planted.\npackage main\n\n"+
			"import (\n\t\"fmt\"\n\t\"os\"\n\n\t\""+vulnerable+"/language\"\n\n"+
			"\t_ \""+function.Framework+"\"\n)\n\n"+
			"func main() { fmt.Println("+call+") }\n").
		WithNewFile(plantedFunction+"/go.mod",
			"module github.com/example/planted/"+plantedFunction+"\n\ngo 1.24\n\n"+
				"require "+framework+" v0.0.0\n\nrequire "+vulnerable+" "+vulnerableVersion+
				"\n\nreplace "+framework+" => ../kyaml\n").
		WithNewFile(plantedFunction+"/go.sum",
			vulnerable+" "+vulnerableVersion+" h1:olpwvP2KacW1ZWvsR7uQhoyTYvKAupfQrRGBFM352Gk=\n"+
				vulnerable+" "+vulnerableVersion+
				"/go.mod h1:u+2+/6zg+i71rQMx5EYifcz6MCKuco9NR6JIITiCfzQ=\n").
		WithNewFile("kyaml/go.mod", "module "+framework+"\n\ngo 1.24\n").
		WithNewFile("kyaml/fn/framework/framework.go",
			"// Package framework is planted.\npackage framework\n")
	// REUSE-IgnoreEnd
}
