// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package toolchain says how a generator asks the command port to run Go over
// source this workspace does not own, wherever that is.
//
// It rests on the command port and cli.
package toolchain

import (
	"io/fs"
	"path"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
)

// limit is how long Go may take, with the download of every module it needs.
const limit = 10 * time.Minute

// Go returns the Go toolchain as a tool, which its module pins and locks. Go is no
// tool module, so its record is stated here: no status but 0 has a meaning.
func Go() command.Tool {
	return command.Tool{
		Module: "modules/golang/go/cmd/golang",
		Record: &cli.Record{CLI: cli.CLI{Name: "go"}},
	}
}

// Request returns the request to run Go with args in the directory dir of source.
// It states each Go setting that can change the answer, so no place Go runs in
// decides one, and leaves where Go keeps its caches to the runner.
func Request(source fs.FS, dir string, args ...string) *command.Request {
	return &command.Request{
		Tool: Go(),
		Args: args,
		Tree: source,
		Dir:  path.Clean(dir),
		Env: map[string]string{
			"CGO_ENABLED": "0",
			"GOENV":       "off",
			// A repository may keep a vendor directory, which need not hold what its
			// go.mod names.
			"GOFLAGS":     "-mod=readonly",
			"GOPROXY":     "https://" + hosts.GoProxy,
			"GOTOOLCHAIN": "local",
			"GOWORK":      "off",
		},
		Limit:   limit,
		Network: true,
	}
}
