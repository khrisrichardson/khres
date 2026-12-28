// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Command replaces writes the replaces of a checkout's own Go modules, as
// go-generate/replaces does, with no Dagger: replaces [DIRECTORY], the root of
// the checkout, or the current directory. It prints each go.mod it changes.
//
// Dagger builds a module from its own go.mod, and go-generate is such a module.
// So when a package gains an import of another module of the repository, what
// builds with it needs the replace before Dagger can write it.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/replaces"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks/host"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/checkout"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "replaces:", err)
		os.Exit(1)
	}
}

// run writes the replaces of the checkout args name, and lists what it changes
// on out.
func run(ctx context.Context, args []string, out io.Writer) error {
	dir := "."

	switch len(args) {
	case 0:
	case 1:
		dir = args[0]
	default:
		return errors.New("usage: replaces [DIRECTORY]")
	}

	changes, err := host.Generate(ctx, dir, nil, &checks.Generator{
		Name:  "go-generate/replaces",
		Files: model.Files(replaces.Files),
		Edits: func(ctx context.Context, place checks.Place) (tree.Edits, error) {
			return replaces.Edits(ctx, place.Tree)
		},
	})
	if err != nil {
		return err
	}

	repository, err := checkout.Open(dir)
	if err != nil {
		return err
	}

	for i := range changes {
		if changes[i].Reason != "" {
			return errors.New(changes[i].Reason)
		}

		if err := repository.Apply(ctx, changes[i].Diff); err != nil {
			return err
		}

		for _, name := range changes[i].Files {
			if _, err := fmt.Fprintln(out, name); err != nil {
				return fmt.Errorf("list what changed: %w", err)
			}
		}
	}

	return nil
}
