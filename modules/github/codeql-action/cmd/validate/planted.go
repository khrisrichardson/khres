// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/codeql-action-validate/internal/dagger/clients/codeql"
)

const (
	// actionsCall and goCall are the functions that Planted controls, by DAG link.
	actionsCall = "dag://#CodeqlActionValidate.actions"
	goCall      = "dag://#CodeqlActionValidate.go"

	// workflow is the planted workflow. injected runs what anyone writes in a comment, and
	// safe does not.
	workflow = ".github/workflows/planted.yaml"
	injected = "on: issue_comment\n" + job + "    - run: echo \"${{ github.event.comment.body }}\"\n"
	safe     = "on: push\npermissions: {}\n" + job + "    - run: echo planted\n"
	job      = "jobs:\n  planted:\n    runs-on: ubuntu-latest\n    steps:\n"

	// program is the planted Go program, and plantedModule its go.mod, which requires
	// nothing, so scanning it downloads nothing. lacking requires a module that is not
	// there, which asks no host for it.
	program       = "main.go"
	plantedModule = "module example.com/planted\n\ngo 1.24\n"
	lacking       = plantedModule + "\nrequire example.com/missing v1.0.0\n\n" +
		"replace example.com/missing => ./missing\n"
	// reads serves any file that a request names, reached serves none, and imports is
	// reached with a package of the module that is not there.
	reads = "package main\n\nimport (\n\t\"net/http\"\n\t\"os\"\n)\n\n" +
		"func main() {\n\thttp.HandleFunc(\"/\", func(w http.ResponseWriter, r *http.Request) {\n" +
		"\t\tcontents, _ := os.ReadFile(r.URL.Query().Get(\"name\"))\n" +
		"\t\t_, _ = w.Write(contents)\n\t})\n\t_ = http.ListenAndServe(\"localhost:80\", nil)\n}\n"
	reached = "package main\n\nfunc main() {}\n"
	imports = "package main\n\nimport \"example.com/missing\"\n\nfunc main() { missing.Planted() }\n"
)

// Planted fails when a function of this module misses a planted flaw.
//
// It fails too when one reports a planted input with no flaw, or passes one it cannot
// judge.
//
// CodeQL exits 0 when it analyzed only part of the code, and says so in its log. A bundle
// that says it another way, or writes what it finds another way, could have a function
// find nothing, which reads as code with no flaw. So this runs both, on the pinned
// bundles: over a workflow that runs what a comment says, one that doesn't, and none at
// all, and over a Go program that serves any file, one that doesn't, and one that requires
// a module that is not there. The last of each must end could not run. It does not read
// the workspace.
//
// Its receipt examines each function, and finds each control that did not end as it must.
// +check
func (v *CodeqlActionValidate) Planted(ctx context.Context) error {
	version, err := codeql.New().Pinned(ctx)

	return control.Check(ctx, "codeql-action-validate planted", version, err, v.controls()...)
}

// controls returns the controls of each function that scans.
func (v *CodeqlActionValidate) controls() []control.Control {
	actions := func(name, contents string) func(context.Context) error {
		return func(ctx context.Context) error {
			return v.Actions(ctx, core.NewDirectory().WithNewFile(name, contents).AsWorkspace())
		}
	}

	inGo := func(goMod, contents string) func(context.Context) error {
		return func(ctx context.Context) error {
			return v.Go(ctx, core.NewDirectory().
				WithNewFile("go.mod", goMod).
				WithNewFile(program, contents).
				AsWorkspace())
		}
	}

	controls := []control.Control{
		{
			Check: actionsCall, Input: "a workflow that runs what a comment says",
			Want: outcome.Findings, At: workflow, Says: "actions/code-injection/critical",
			Run: actions(workflow, injected),
		},
		{
			Check: actionsCall, Input: "a workflow with no flaw",
			Want: outcome.Clean, At: workflow, Run: actions(workflow, safe),
		},
		{
			Check: actionsCall, //nolint:daggercontrol // a function that is called, not a check
			Input: "no workflow",
			Want:  outcome.CouldNotRun, Says: "did not detect any code",
			Run: actions(".github/README.md", "No workflow.\n"),
		},
		{
			Check: goCall, Input: "a program that serves any file",
			Want: outcome.Findings, At: program, Says: "go/path-injection",
			Run: inGo(plantedModule, reads),
		},
		{
			Check: goCall, Input: "a program with no flaw",
			Want: outcome.Clean, At: program, Run: inGo(plantedModule, reached),
		},
		{
			Check: goCall, //nolint:daggercontrol // a function that is called, not a check
			Input: "a program that requires a module that is not there",
			Want:  outcome.CouldNotRun, Says: "example.com/missing", Run: inGo(lacking, imports),
		},
	}

	return controls
}
