// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"

	"dagger/golang/internal/dagger"
	cobragenerate "dagger/golang/internal/dagger/clients/cobra-generate"
)

// bindingsFile is the file Bindings writes.
const bindingsFile = "commands.gen.go"

// bindingsGenerator is the generator the file's header names: Bindings, as
// module/function, as a check names it.
const bindingsGenerator = "golang/bindings"

// bindingsFiles is what Bindings writes, bindingsFile, which it derives from
// the pinned go rather than from the workspace.
var bindingsFiles = declaration.Files{
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, InModule: true, Paths: []string{bindingsFile},
	}},
}

// Bindings regenerates commands.gen.go from the pinned go.
//
// One method per subcommand. Its stale check fails when the pin moved and the
// bindings were not regenerated.
// +generate
func (m *Golang) Bindings(
	ctx context.Context,
	ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, bindingsFiles, &cs, &err)

	commands, err := helpCommands(ctx, m.Ctr, nil)
	if err != nil {
		return nil, err
	}

	file := cobragenerate.New().Render(goBinary, "Golang", commands,
		cobragenerate.CobraGenerateRenderOpts{Generator: bindingsGenerator})

	return bindingsFiles.WithDaggerModuleFile(ctx, ws, bindingsFile, file)
}

// helpCommands lists the subcommands "go help" shows under parents, one level
// deep, as cobra-generate's Render takes them: the verbs, a tab, then the
// one-line help.
func helpCommands(
	ctx context.Context,
	ctr *dagger.Container,
	parents []string,
) ([]string, error) {
	args := append([]string{goBinary, "help"}, parents...)

	out, err := ctr.WithExec(args).Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", strings.Join(args, " "), err)
	}

	var commands []string

	for verb, short := range helpSection(out) {
		next := append(slices.Clone(parents), verb)
		commands = append(commands, strings.Join(next, " ")+"\t"+short)

		if len(parents) > 0 {
			continue
		}

		sub, err := helpCommands(ctx, ctr, next)
		if err != nil {
			return nil, err
		}

		commands = append(commands, sub...)
	}

	return commands, nil
}

// helpSection yields each verb and its one-line help from the "The commands
// are:" section of go help output, in order.
func helpSection(out string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		in := false

		for line := range strings.Lines(out) {
			trimmed := strings.TrimSpace(line)
			switch {
			case trimmed == "The commands are:":
				in = true

				continue
			case !in:
				continue
			case strings.HasPrefix(trimmed, "Use \"go help"),
				strings.HasPrefix(trimmed, "Additional help topics"):
				return
			}

			verb, short, ok := strings.Cut(trimmed, " ")
			if !ok || verb == "help" {
				continue
			}

			if !yield(verb, strings.TrimSpace(short)) {
				return
			}
		}
	}
}
