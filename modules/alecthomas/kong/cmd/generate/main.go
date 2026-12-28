// Package main is a Dagger module that writes bindings for a kong CLI: one
// method per command, with the command's own flags, read from the help kong
// prints for each inside the tool's own pinned image. Rendering is shared with
// spf13/cobra/cmd/generate.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sync/errgroup"

	"dagger/kong-generate/internal/dagger"
	cobragenerate "dagger/kong-generate/internal/dagger/clients/cobra-generate"
)

// kongGenerator is the generator Commands names in the generated file's header,
// as module/function, as a check names it.
const kongGenerator = "kong-generate/commands"

// helpColumns is how wide kong is told its terminal is, so that it wraps no help.
const helpColumns = "10000"

// KongGenerate walks kong CLIs and renders their Dagger command bindings.
type KongGenerate struct{}

// Commands reads a kong CLI's command tree and returns commands.gen.go.
//
// A flag every command takes from the CLI itself, such as --log-level, gets no
// argument, and one that may take a secret on the command line gets none unless
// types says what it takes. A flag kong prints as --[no-]name gets two, name and
// no-name.
//
// Example:
//
//	dagger call commands --ctr=ghcr.io/example/widget:v1.2.3 \
//	  --bin=widget --type-name=Widget export --path=commands.gen.go
func (*KongGenerate) Commands(
	ctx context.Context,
	// Container with the CLI on its PATH, usually the tool's pinned image.
	ctr *dagger.Container,
	// The CLI binary, e.g. "widget".
	bin string,
	// Go type of the module, e.g. "Widget".
	typeName string,
	// The Dagger module's name, e.g. "widget", which the bindings import its
	// generated dagger package by when a flag takes a file, directory or secret.
	// +optional
	module string,
	// The types the tool's record sets for flags whose type kong's help does not
	// say, each "[verbs ]--flag=Type[:ENV]", as cobra-generate's Commands takes
	// them, such as "sign --key=Secret".
	// +optional
	types []string,
) (*dagger.File, error) {
	ctr = ctr.WithEnvVariable("COLUMNS", helpColumns)

	commands, flags, err := walk(ctx, bin,
		func(ctx context.Context, path []string) (string, error) {
			args := append(append([]string{bin}, path...), "--help")

			// Kong's help lists more than commands, so a word that is none is asked too,
			// and fails.
			return ctr.WithExec(args, dagger.ContainerWithExecOpts{
				Expect: dagger.ReturnTypeAny,
			}).Stdout(ctx)
		})
	if err != nil {
		return nil, err
	}

	return cobragenerate.New().Render(bin, typeName, commands, cobragenerate.CobraGenerateRenderOpts{
		Generator: kongGenerator, Module: module, Flags: flags, Types: types,
	}), nil
}

// asking returns the help a CLI prints for the command at path, or for itself
// when path is empty.
type asking func(ctx context.Context, path []string) (string, error)

// walk returns the commands of bin that run, each "verbs<TAB>description", and
// their own flags, each "verbs<TAB>flag as pflag prints it", as help prints them.
//
// It asks for the help of every row of a help that may be a command: one is a
// command when the help printed for it is its own. A command that holds others is
// left out, since only those run.
func walk(ctx context.Context, bin string, help asking) (commands, flags []string, err error) {
	root, err := help(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("%s --help: %w", bin, err)
	}

	var found []command

	asked := map[string]bool{}

	for level := unasked(asked, rows(root)); len(level) > 0; {
		var next []row

		read, err := readAll(ctx, bin, help, level)
		if err != nil {
			return nil, nil, err
		}

		for _, c := range read {
			switch {
			case c == nil:
			case c.Group && len(c.Rows) == 0:
				return nil, nil, fmt.Errorf("%s %s --help lists no command it holds",
					bin, strings.Join(c.Path, " "))
			case c.Group:
				next = append(next, c.Rows...)
			default:
				found = append(found, *c)
			}
		}

		level = unasked(asked, next)
	}

	if len(found) == 0 {
		// An empty tree is a failed walk, not a CLI without commands.
		return nil, nil, fmt.Errorf("%s --help: no commands found", bin)
	}

	commands, flags = entries(found, parseFlags(root))

	return commands, flags, nil
}

// readAll reads the command of each of level, nil for a row that is none.
func readAll(ctx context.Context, bin string, help asking, level []row) ([]*command, error) {
	read := make([]*command, len(level))

	g, ctx := errgroup.WithContext(ctx)
	for i, r := range level {
		g.Go(func() error {
			name := bin + " " + strings.Join(r.Path, " ")

			printed, err := help(ctx, r.Path)
			if err != nil {
				return fmt.Errorf("%s --help: %w", name, err)
			}

			c, ok := parseCommand(r, printed)
			if !ok && r.Sure {
				return errors.New(name + " is listed as a command, but its help is not its own")
			}

			if ok {
				read[i] = c
			}

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	return read, nil
}

// unasked returns those of rows whose path asked does not have, and adds them.
func unasked(asked map[string]bool, rows []row) []row {
	var out []row

	for _, r := range rows {
		path := strings.Join(r.Path, " ")
		if !asked[path] {
			asked[path] = true

			out = append(out, r)
		}
	}

	return out
}

// entries returns found as cobra-generate's Render takes commands and flags,
// without the flags of the CLI itself: those root, its own help, prints and so
// does every command.
func entries(found []command, root []flag) (commands, flags []string) {
	shared := map[string]int{}

	for _, c := range found {
		for _, f := range c.Flags {
			shared[f.Name]++
		}
	}

	own := map[string]bool{}
	for _, f := range root {
		own[f.Name] = shared[f.Name] == len(found)
	}

	for _, c := range found {
		path := strings.Join(c.Path, " ")
		commands = append(commands, path+"\t"+c.Description)

		for _, f := range c.Flags {
			if !own[f.Name] && f.Name != helpFlag {
				flags = append(flags, path+"\t"+f.pflag())
			}
		}
	}

	return commands, flags
}
