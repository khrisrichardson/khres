// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/compatibility"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/flag"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/interfaces"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/dagger-validate/internal/dagger"
)

// flagsFiles is what Flags reads: the workspace's configuration, which names
// its modules, and the modules, whose arguments it reads.
var flagsFiles = declaration.Files{Inputs: declaration.ModuleFiles, DaggerModules: true}

// Flags fails when an argument has the name of a flag Dagger's CLI has.
//
// It fails too when it could not read the configuration or the modules.
//
// dagger call makes a flag of each argument of the function it calls, and
// stops when the CLI has one of that name, such as output or workspace. It gets
// that far only when something follows the function's name, so such a function
// runs alone, but nobody can pass it any argument or call a function of its
// result from the command line. dagger check, dagger generate and a call from
// code all work, and dagger call --help prints as usual. It reads the arguments of every
// function and constructor of the workspace's modules from Dagger's type
// definitions, one Dagger fills itself among them, since the CLI makes a flag
// of that too. The taken names are those of the CLI this module was released
// with. Its receipt examines each module and finds each such argument.
// +check
func (*DaggerValidate) Flags(ctx context.Context, ws *dagger.Workspace) error {
	workspace := flagsFiles.Workspace(ws)

	return keep(ctx, "dagger-validate flags", func(run *sarif.Run) error {
		modules, err := interfaces.Read(ctx, workspace)
		if err != nil {
			return err
		}

		judgeFlags(run, modules)

		return nil
	})
}

// judgeFlags fills run from modules: the directory of each, examined, and each
// argument whose flag Dagger's CLI has taken.
func judgeFlags(run *sarif.Run, modules []compatibility.Module) {
	var found []finding

	for i := range modules {
		m := &modules[i]
		outcome.Reported(run, outcome.KindDirectory, m.Dir)

		for _, o := range m.Objects {
			if o.Constructor != nil {
				found = append(found, takenFlags(m, o.Name, o.Constructor.Args)...)
			}

			for _, f := range o.Functions {
				found = append(found, takenFlags(m, o.Name+"."+f.Name, f.Args)...)
			}
		}
	}

	judge(run, "flag-taken", found)
}

// takenFlags returns a finding for each of args, the arguments of the function
// of m at path, whose flag Dagger's CLI has taken.
func takenFlags(m *compatibility.Module, path string, args []compatibility.Arg) []finding {
	var found []finding

	for _, a := range args {
		if flag.Taken(a.Name) {
			found = append(found, finding{file: m.Dir, message: fmt.Sprintf(
				"%s: %s(%s) takes the flag --%s, which dagger call has of its own, so the "+
					"command line can pass the function no argument and call nothing of its "+
					"result: rename the argument",
				m.Name, path, a.Name, flag.Name(a.Name))})
		}
	}

	return found
}
