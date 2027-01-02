// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile/workspace"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
)

// The planted Go modules, by name and directory: user has used as a client, and apart
// has none and is none's.
const (
	plantedUsed  = "used"
	plantedUser  = "user"
	plantedApart = "apart"
)

const (
	// goSDK is the name dagger.toml records the SDK of the planted modules by.
	goSDK = "go"
	// goSource is the file of a planted module that is written by hand, and goCode one
	// the SDK writes.
	goSource = "/main.go"
	goCode   = "/dagger.gen.go"
	// usedBindings are user's bindings of used.
	usedBindings = plantedUser + "/internal/dagger/clients/" + plantedUsed + "/" +
		plantedUsed + ".gen.go"
	// outOfDate is the rule of a file that is not what its generator writes.
	outOfDate = "out-of-date"
)

// goModules returns the planted modules as their author writes them, before the SDK
// generates any code, in a workspace with the SDK config records.
func goModules(config string) (*core.Directory, error) {
	planted, err := daggertoml.SDKAlone(config, goSDK)
	if err != nil {
		return nil, fmt.Errorf("plant Go modules: %w", err)
	}

	dir, entries := core.NewDirectory(), []string{planted}

	for _, name := range []string{plantedUsed, plantedUser, plantedApart} {
		entry := fmt.Sprintf("\n[modules.%s]\nsource = %q\n\n[sdks.%s.scopes.%s]\n"+
			"is-module = true\nname = %q\n", name, name, goSDK, name, name)
		if name == plantedUser {
			entry += "clients = [\"./" + plantedUsed + "\"]\n"
		}

		entries = append(entries, entry)

		dir = dir.
			WithNewFile(name+goSource, goModule(name)).
			WithNewFile(name+"/go.mod", "module dagger/"+name+"\n\ngo 1.27.0\n").
			WithNewFile(name+"/dagger-module.toml", "name = \""+name+"\"\n")
	}

	return dir.WithNewFile(declaration.Config, strings.Join(entries, "")), nil
}

// goModule returns the source of the planted Go module name, whose main object has one
// function.
func goModule(name string) string {
	object := objectOf(name)

	return "// Package main is a planted module.\npackage main\n\n" +
		"// " + object + " is its main object.\ntype " + object + " struct{}\n\n" +
		"// Read reads nothing.\nfunc (*" + object + ") Read() string { return \"\" }\n"
}

// objectOf returns the name of the main object of the planted module name.
func objectOf(name string) string { return strings.ToUpper(name[:1]) + name[1:] }

// edit is a change to the planted modules: files, by their paths, with what is added to
// the end of each.
type edit map[string]string

// added returns the edit that adds a function to the planted module name, and so to
// what the SDK writes for it.
func added(name string) edit {
	return edit{name + goSource: "\n// Added reads nothing.\nfunc (*" + objectOf(name) +
		") Added() string { return \"\" }\n"}
}

// on returns dir with e made.
func (e edit) on(ctx context.Context, dir *core.Directory) (*core.Directory, error) {
	for name, more := range e {
		contents, err := dir.File(name).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read the planted %s: %w", name, err)
		}

		dir = dir.WithNewFile(name, contents+more)
	}

	return dir, nil
}

// plantedReconcile is a reconcile of the planted Go modules, in a workspace with the SDK
// config records. Their code is generated, what stale adds left out of date, and
// changed is the change the reconcile starts from.
type plantedReconcile struct {
	config         string
	stale, changed edit
	// all has every generator run.
	all bool
}

// run runs the reconcile and keeps a receipt of it, as a check of reconciled's verdict
// would: it examines each file the SDK writes, and finds each it writes otherwise.
func (p plantedReconcile) run(ctx context.Context) error {
	return keep(ctx, "reconcile reconciled", func(run *sarif.Run) error {
		source, err := goModules(p.config)
		if err != nil {
			return err
		}

		opts := reconcile.Options{All: true, Log: os.Stderr}

		generated, err := workspace.Reconcile(ctx, source.AsWorkspace(), core.NewChangeset(), opts)
		if err != nil {
			return err
		}

		before, err := p.stale.on(ctx, source.WithChanges(generated))
		if err != nil {
			return err
		}

		after, err := p.changed.on(ctx, before)
		if err != nil {
			return err
		}

		opts.All = p.all

		found, err := workspace.Reconcile(ctx, after.AsWorkspace(), after.Changes(before), opts)
		if err != nil {
			return err
		}

		examined, err := after.Glob(ctx, "**/*.gen.go")
		if err != nil {
			return err
		}

		changed, err := treedirectory.Changes{Changeset: found}.Changed(ctx, nil, nil)
		if err != nil {
			return err
		}

		judgment := checks.Judgment{Kind: outcome.KindFile, Examined: examined}
		for _, name := range changed {
			judgment.Found = append(judgment.Found, checks.Finding{
				URI: name, Rule: outOfDate, Message: "it is not what its generator writes",
			})
		}

		judgment.Record(run)

		return nil
	})
}

// reconciledControls returns the controls of a reconcile, on Go modules in a workspace
// with the SDK config records. There are none when it records no such SDK: then it generates no
// module's code, and a reconcile has none to leave out.
func reconciledControls(config string) []control.Control {
	if sdks, err := daggertoml.SDKModules(config); err == nil && sdks[goSDK] == "" {
		return nil
	}

	// The same module is out of date in both, and the change is to another.
	missed := plantedReconcile{
		config:  config,
		stale:   added(plantedApart),
		changed: edit{plantedUser + goSource: "\n// A comment.\n"},
	}

	every := missed
	every.all = true

	controls := []control.Control{
		{
			Input: "a new function of a module another has as a client",
			Want:  outcome.Findings, At: usedBindings, Says: outOfDate,
			Run: plantedReconcile{config: config, changed: added(plantedUsed)}.run,
		},
		{
			Input: "code out of date that the change does not reach",
			Want:  outcome.Clean, At: plantedApart + goCode, Run: missed.run,
		},
		{
			Input: "the same code, with every generator run",
			Want:  outcome.Findings, At: plantedApart + goCode, Says: outOfDate, Run: every.run,
		},
		{
			Input: "a change that does not build",
			Want:  outcome.CouldNotRun, Says: "generate SDK scope \"" + plantedUser + "\"",
			Run: plantedReconcile{
				config: config, changed: edit{plantedUser + goSource: "func {\n"},
			}.run,
		},
	}

	for i := range controls {
		//nolint:daggercontrol // reconciled is a function that CI calls, not a check
		controls[i].Check = reconciledCall
	}

	return controls
}
