// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package directory gives the repository the planted package writes as a Dagger
// Directory, so a check that reads a workspace's commits can be run on it.
//
// It rests on planted.
package directory

import (
	"errors"
	"fmt"
	"os"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/planted"
)

// New returns a directory with a repository of commits, and the hash of each. It is
// for a function that runs in Dagger, in whose container it writes the repository.
func New(commits ...planted.Commit) (repository *core.Directory, hashes []string, err error) {
	dir, err := os.MkdirTemp("", "planted-")
	if err != nil {
		return nil, nil, fmt.Errorf("make a directory for the repository: %w", err)
	}

	hashes, err = planted.Write(dir, commits...)
	if err != nil {
		return nil, nil, errors.Join(err, os.RemoveAll(dir))
	}

	return core.NewHost().Directory(dir), hashes, nil
}
