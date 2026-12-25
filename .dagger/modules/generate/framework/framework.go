// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package framework finds the framework a Go CLI reads its commands with, from
// what the CLI's own packages import.
//
// It rests on the command port, golist and cli.
package framework

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/golist"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// limit is how long Go may take to list a CLI's packages, with the download of
// every module they need.
const limit = 10 * time.Minute

// Go returns the Go toolchain as a tool, which its module pins and locks. Go is no
// tool module, so its record is stated here: no status but 0 has a meaning.
func Go() command.Tool {
	return command.Tool{
		Module: "modules/golang/go/cmd/golang",
		Record: &cli.Record{CLI: cli.CLI{Name: "go"}},
	}
}

// Find returns the framework of the CLI whose main package is pkg, as Go names it
// from the directory dir of source: cobra, kingpin or flag. runner runs Go.
//
// It fails when Go can't list the CLI's packages, or lists none that imports
// anything, since that says nothing of its framework.
func Find(
	ctx context.Context, runner command.Runner, source fs.FS, dir, pkg string,
) (string, error) {
	name := path.Join(dir, pkg)

	listed, err := runner.Run(ctx, &command.Request{
		Tool: Go(),
		// Only what golist reads: to list every field, Go would ask git about the
		// source.
		Args: []string{"list", "-deps", "-json=ImportPath,Name,Module,Imports", pkg},
		Tree: source,
		Dir:  path.Clean(dir),
		Env: map[string]string{
			"CGO_ENABLED": "0",
			"GOENV":       "off",
			// A repository may keep a vendor directory, which need not hold what its
			// go.mod names.
			"GOFLAGS":     "-mod=readonly",
			"GOPROXY":     "https://proxy.golang.org",
			"GOTOOLCHAIN": "local",
			"GOWORK":      "off",
		},
		Limit:   limit,
		Network: true,
	})
	if err != nil {
		return "", fmt.Errorf("list the imports of %s: %w", name, err)
	}

	imports, err := golist.OwnImports(listed.Stdout)
	if err != nil {
		return "", fmt.Errorf("read the imports of %s: %w", name, err)
	}

	if len(imports) == 0 {
		return "", command.Failed(
			errors.New("go listed no import of "+name), listed.Stderr)
	}

	framework, err := cli.FrameworkOf(imports)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}

	return framework, nil
}
