// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	"dagger/validate/internal/dagger"
)

// pinsFiles is what Pins reads: the YAML, Go and TOML files a pin may be in, the
// .krmignore, which says which hold stale pins on purpose, and .gitattributes,
// which says which files are generated.
var pinsFiles = declaration.Files{
	Inputs: slices.Concat(pins.MarkedPatterns, []string{declaration.AttributesFiles}),
}

// Pins fails when a pin's marker cannot be read or disagrees with its setter.
//
// A pin's marker, # pin: <purl>, names the package its value is a version of,
// and its setter, # kpt-set: ${<source>}, where that version is looked up. A
// line that holds both must name one source in both, or the inventory read
// from the markers would list another package than the one the setter moves.
// Every pin whose setter names a source has both, but the name of a release's
// file, which follows from its version. So does every value a digest fixes whose
// setter names a file of the workspace, such as the Dagger engine's image, whose
// purl the generator that writes it holds it to. A marker that names no package, or that stands
// beside no value, is refused wherever it is, since a pin nobody can read
// goes stale unseen.
//
// A value with neither is a pin all the same when a digest or a full commit
// fixes it: an image or a version at a sha256, a tag at a sha1, or a GitHub
// Action or a Dagger module at its commit. It must have a marker too, in every YAML, Go
// and TOML file but Go's tests, those .krmignore lists and the generated ones. A version alone
// looks like any other string, so one with no marker is not found, and neither
// is a digest inside a longer text, such as a script. A pinned.go is the
// exception: it holds a module's pins and nothing else, so each of its strings
// must have a marker.
//
// Its receipt examines each file that holds a marker, a setter or such a value
// and each pinned.go,
// and finds each line that breaks this.
// +check
func (*Validate) Pins(ctx context.Context, ws *dagger.Workspace) error {
	src := pinsFiles.Source(ws)

	return keep(ctx, "validate pins", func(run *sarif.Run) error {
		examined, wrong, err := pins.Mismarked(ctx, treedirectory.Tree{Directory: src})
		if err != nil {
			return err
		}

		found := make([]checks.Finding, 0, len(wrong))
		for _, w := range wrong {
			found = append(found, checks.Finding{URI: w.File, Rule: "pin-marker", Message: w.Message})
		}

		outcome.Reported(run, outcome.KindFile, examined...)
		judge(run, found)

		return nil
	})
}
