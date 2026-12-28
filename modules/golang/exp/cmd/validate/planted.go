// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted"
	planteddirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/exp-validate/internal/dagger/clients/apidiff"
)

const (
	// exportedAPICheck is the check that Planted controls, by DAG link.
	exportedAPICheck = "dag://#ExpValidate.exportedApi"
	// library is the directory of the planted library, which the module at the root
	// requires. Neither requires another, so checking them downloads nothing.
	library       = "library"
	libraryFile   = library + "/library.go"
	libraryModule = "module example.com/library\n\ngo 1.24\n"
	appModule     = "module example.com/planted\n\ngo 1.24\n\n" +
		"require example.com/library v0.0.0\n\n" +
		"replace example.com/library => ./library\n"
	// released is the library's package as released, and broken is one without what
	// it exports.
	released = "package library\n\n// Planted is planted.\nfunc Planted() {}\n"
	broken   = "package library\n"
)

// Planted fails when the check of exported APIs misses a planted problem.
//
// It fails too when the check reports a planted break that its commit announces, or
// passes a history it cannot judge.
//
// A release of apidiff that writes a break another way could have the check find
// nothing, which reads as an API with no break. So this runs the check, on the pinned
// apidiff, over planted histories of a library: one whose last commit removes a
// function and does not say so, one that says so, one that adds a function, and one
// whose tags name no release, which must end could not run. It does not read the
// workspace.
//
// Its receipt examines the check, and finds each control that did not end as it must.
// +check
func (v *ExpValidate) Planted(ctx context.Context) error {
	version, err := apidiff.New().Pinned(ctx)

	var controls []control.Control
	if err == nil {
		controls, err = v.controls()
	}

	return control.Check(ctx, "exp-validate planted", version, err, controls...)
}

// controls returns the controls of the check of exported APIs.
func (v *ExpValidate) controls() ([]control.Control, error) {
	const release, unannounced = "v1.0.0", "feat: plant"

	planned := []struct {
		control.Control

		// tag is that of the first commit, and message and code those of the second.
		tag, message, code string
	}{
		{
			Input: "a removed function that the commit does not announce",
			Want:  outcome.Findings, Says: "unmarked-break",
			tag: release, message: unannounced, code: broken,
		},
		{
			Input: "a removed function that the commit announces",
			Want:  outcome.Clean, At: library,
			tag: release, message: "feat!: plant", code: broken,
		},
		{
			Input: "an added function", Want: outcome.Clean, At: library,
			tag: release, message: unannounced,
			code: released + "\n// Added is planted too.\nfunc Added() {}\n",
		},
		{
			Input: "a history whose tags name no release",
			Want:  outcome.CouldNotRun, Says: "no tag matches",
			tag: "planted", message: unannounced, code: broken,
		},
	}

	out := make([]control.Control, len(planned))

	for i := range planned {
		p := &planned[i]

		repository, hashes, err := planteddirectory.New(
			planted.Commit{Message: "feat: release", Tag: p.tag, Files: map[string]string{
				"go.mod": appModule, library + "/go.mod": libraryModule, libraryFile: released,
			}},
			planted.Commit{Message: p.message, Files: map[string]string{libraryFile: p.code}},
		)
		if err != nil {
			return nil, err
		}

		out[i] = p.Control
		out[i].Check = exportedAPICheck
		out[i].Run = func(ctx context.Context) error {
			return v.ExportedAPI(ctx, repository.AsWorkspace())
		}

		if p.Want == outcome.Findings {
			out[i].At = "git:" + hashes[len(hashes)-1]
		}
	}

	return out, nil
}
