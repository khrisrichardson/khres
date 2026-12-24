// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"dagger.io/dagger/core"

	"dagger/vuln-validate/internal/dagger"
)

// databaseRoot is where a vulnerability database the caller gives is mounted.
const databaseRoot = "/vulndb"

// databaseFiles match a file of each form of database govulncheck reads: the
// index of one laid out as vuln.go.dev serves it, and an advisory of one that
// is a list of advisories, as data/osv of Go's vulndb repository is.
var databaseFiles = []string{"index/modules.json", "GO-*.json"}

// errNoDatabase is why a check could not run with a directory that is not a Go
// vulnerability database.
var errNoDatabase = errors.New("the database given is not a Go vulnerability database")

// withDatabase returns ctr, which govulncheck runs in, with database mounted,
// and the arguments that make govulncheck scan with it, or, when database is
// nil, ctr and no arguments.
//
// Dagger gives a later run the result of an earlier one whose inputs are the
// same, which vuln.go.dev is not among. So ctr holds the day, and a scan is one
// of that day.
//
// govulncheck takes any directory without an index for a list of advisories, and
// one that holds none for a database with no vulnerability, which every scan
// passes. So a directory with no file of either form is an error here.
func withDatabase(
	ctx context.Context, ctr *core.Container, database *dagger.Directory, now time.Time,
) (*core.Container, []string, error) {
	if database == nil {
		return ctr.WithEnvVariable("SCANNED_ON", now.UTC().Format(time.DateOnly)), nil, nil
	}

	holds, err := holdsDatabase(ctx, database)
	if err != nil {
		return nil, nil, fmt.Errorf("read the vulnerability database: %w", err)
	}

	if !holds {
		return nil, nil, fmt.Errorf("%w: it holds neither %s",
			errNoDatabase, strings.Join(databaseFiles, " nor "))
	}

	return ctr.WithMountedDirectory(databaseRoot, database),
		[]string{"-db", "file://" + databaseRoot}, nil
}

// holdsDatabase reports whether dir has a file of databaseFiles.
func holdsDatabase(ctx context.Context, dir *dagger.Directory) (bool, error) {
	for _, pattern := range databaseFiles {
		found, err := dir.Glob(ctx, pattern)
		if err != nil {
			return false, err
		}

		if len(found) > 0 {
			return true, nil
		}
	}

	return false, nil
}
