// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"slices"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted"
	planteddirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
)

const (
	// commitsCheck and interfacesCheck are the checks that Planted controls, by DAG link.
	commitsCheck    = "dag://#ConventionalcommitsOrgValidate.commits"
	interfacesCheck = "dag://#ConventionalcommitsOrgValidate.daggerInterfaces"
	// typed is a header a release counts.
	typed = "feat: plant"
	// record is a decision record, of adr-tools' form, up to its decision.
	record     = "# Planted\n\n## Context\n\nNone.\n\n## Decision\n\n"
	recordFile = "planted.md"
	// plantedModule is the directory of the planted Dagger module.
	plantedModule = "module"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted commit with no problem, or passes files it
// cannot judge.
//
// A check that reads no message, trailer or change reads as a commit with no problem.
// So this runs the check of commits over planted ones: one that breaks each rule, one
// that breaks none, a merge of each kind, and files in no repository, which must end
// could not run. And it runs the check of Dagger interfaces over planted histories of
// a module: one whose last commit removes a function and does not say so, one that says
// so, one that adds a function, and one whose tags name no release, which must end could
// not run. It does not read the workspace.
//
// Its receipt examines each check, and finds each control that did not end as it must.
// +check
func (v *ConventionalcommitsOrgValidate) Planted(ctx context.Context) error {
	version, err := module.Version(ctx)

	var controls []control.Control
	if err == nil {
		controls, err = v.commitsControls()
	}

	if err == nil {
		var more []control.Control

		more, err = v.interfacesControls()
		controls = append(controls, more...)
	}

	return control.Check(ctx, "conventionalcommits-org-validate planted", version, err,
		controls...)
}

// commitsControls returns the controls of the check of commits.
func (v *ConventionalcommitsOrgValidate) commitsControls() ([]control.Control, error) {
	on := func(dir *core.Directory) func(context.Context) error {
		return func(ctx context.Context) error { return v.Commits(ctx, dir.AsWorkspace()) }
	}

	decides := func(decision string) planted.Commit {
		return planted.Commit{
			Message: typed, Files: map[string]string{recordFile: record + decision + "\n"},
		}
	}

	// merge returns a commit, and a merge into it of as many as brought says.
	merge := func(brought int) []planted.Commit {
		return append(slices.Repeat([]planted.Commit{{Message: typed}}, brought+1),
			planted.Commit{Message: "Merge a pull request", Merges: brought})
	}

	var out []control.Control

	for _, c := range []struct {
		input, rule string
		commits     []planted.Commit
	}{
		{"a header with no type", "header", []planted.Commit{{Message: "plant"}}},
		{"a trailer that names no issue", "trailers", []planted.Commit{
			{Message: typed + "\n\nA body.\n\nRefs: planted\n"},
		}},
		{
			"a decision changed with no reason", "decision-reason",
			[]planted.Commit{decides("Yes."), decides("No.")},
		},
		{"a merge of two commits", "one-commit", merge(2)},
		{input: "a merge of one commit", commits: merge(1)},
		{input: "a commit with nothing wrong", commits: []planted.Commit{{Message: typed}}},
	} {
		repository, hashes, err := planteddirectory.New(c.commits...)
		if err != nil {
			return nil, err
		}

		want := outcome.Findings
		if c.rule == "" {
			want = outcome.Clean
		}

		// Of a merge, the commit judged is the last it merges in.
		judged := len(hashes) - 1
		if c.commits[judged].Merges > 0 {
			judged--
		}

		out = append(out, control.Control{
			Check: commitsCheck, Input: c.input, Want: want,
			At: "git:" + hashes[judged], Says: c.rule, Run: on(repository),
		})
	}

	return append(out, control.Control{
		Check: commitsCheck, Input: "files in no repository",
		Want: outcome.CouldNotRun, Says: "not in a git repository",
		Run: on(core.NewDirectory().WithNewFile(recordFile, record)),
	}), nil
}

// moduleOf returns the main object of the planted module, in Dang, so that Dagger loads
// it with nothing to build. It has the functions given, by name.
func moduleOf(functions ...string) string {
	const body = ": String! { \"planted\" }\n"

	return "type Planted {\n  pub " + strings.Join(functions, body+"  pub ") + body + "}\n"
}

// interfacesControls returns the controls of the check of Dagger interfaces.
func (v *ConventionalcommitsOrgValidate) interfacesControls() ([]control.Control, error) {
	const release, code, kept, gone = "v1.0.0", plantedModule + "/main.dang", "kept", "gone"

	planned := []struct {
		control.Control

		// tag is that of the first commit, and message and code those of the second.
		tag, message, code string
	}{
		{
			Input: "a removed function that the commit does not announce",
			Want:  outcome.Findings, Says: "unmarked-break",
			tag: release, message: typed, code: moduleOf(kept),
		},
		{
			Input: "a removed function that the commit announces",
			Want:  outcome.Clean, At: plantedModule,
			tag: release, message: "feat!: plant", code: moduleOf(kept),
		},
		{
			Input: "an added function", Want: outcome.Clean, At: plantedModule,
			tag: release, message: typed, code: moduleOf(kept, gone, "added"),
		},
		{
			Input: "a history whose tags name no release",
			Want:  outcome.CouldNotRun, Says: "no tag matches",
			tag: "planted", message: typed, code: moduleOf(kept),
		},
	}

	out := make([]control.Control, len(planned))

	for i := range planned {
		p := &planned[i]

		repository, hashes, err := planteddirectory.New(
			planted.Commit{Message: "feat: release", Tag: p.tag, Files: map[string]string{
				declaration.Config: "[modules.planted]\nsource = \"" + plantedModule + "\"\n",
				plantedModule + "/dagger-module.toml": "name = \"planted\"\n" +
					"engineVersion = \"v1.0.0\"\n\n[runtime]\nsource = \"dang\"\n",
				code: moduleOf(kept, gone),
			}},
			planted.Commit{Message: p.message, Files: map[string]string{code: p.code}},
		)
		if err != nil {
			return nil, err
		}

		out[i] = p.Control
		out[i].Check = interfacesCheck
		out[i].Run = func(ctx context.Context) error {
			return v.DaggerInterfaces(ctx, repository.AsWorkspace())
		}

		if p.Want == outcome.Findings {
			out[i].At = "git:" + hashes[len(hashes)-1]
		}
	}

	return out, nil
}
