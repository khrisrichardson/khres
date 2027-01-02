// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile/workspace"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/reconcile/internal/dagger"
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

		return record(ctx, run, examined, found)
	})
}

// record records in run that examined were judged, and finds each file that written changes, as
// one that is not what its generator writes.
func record(
	ctx context.Context, run *sarif.Run, examined []string, written *core.Changeset,
) error {
	changed, err := treedirectory.Changes{Changeset: written}.Changed(ctx, nil, nil)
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
}

// plantedSDKFiles is what PlantedSDK reads: the workspace's configuration, for the SDK it
// records.
var plantedSDKFiles = declaration.Files{Inputs: []string{declaration.Config}}

// PlantedSDK fails when a reconcile leaves out code that the workspace's Go SDK generates.
//
// It runs a reconcile on planted Go modules, whose code the SDK that the workspace's
// dagger.toml records generates: after a change to one, the bindings of the module that
// has it as a client must be found out of date, and code that no change reaches only by
// a reconcile of everything. An SDK that recorded clients or directories another way
// could have a reconcile leave out what a change reaches, which reads as code that is up
// to date. In a workspace that records no such SDK it could not run.
// +check
//
//nolint:daggercontrol // it plants its inputs, and reads the workspace for the SDK to run
func (*Reconcile) PlantedSDK(ctx context.Context, ws *dagger.Workspace) error {
	version, err := module.Version(ctx)

	config, readErr := plantedSDKFiles.Source(ws).File(declaration.Config).Contents(ctx)
	if readErr == nil {
		readErr = recordsGo(config)
	}

	return control.Check(ctx, "reconcile planted-sdk", version, errors.Join(err, readErr),
		reconciledControls(config)...)
}

// recordsGo returns an error unless config, a dagger.toml, records the Go SDK.
func recordsGo(config string) error {
	sdks, err := daggertoml.SDKModules(config)
	if err != nil {
		return err
	}

	if sdks[goSDK] == "" {
		return errors.New(declaration.Config + " records no Go SDK, so this would judge nothing: " +
			"leave it out of what this workspace runs, or record one")
	}

	return nil
}

// reconciledControls returns the controls of a reconcile, on Go modules in a workspace
// with the SDK config records.
func reconciledControls(config string) []control.Control {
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
