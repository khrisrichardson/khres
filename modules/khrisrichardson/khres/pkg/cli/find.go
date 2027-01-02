// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Files is what Find reads of a source tree, as any tree of the engine offers it: the files that
// match a pattern, and what one holds.
type Files interface {
	Glob(ctx context.Context, pattern string) ([]string, error)
	Contents(ctx context.Context, name string) (string, error)
}

// Recorded is a tool module's record, and the File that holds it.
type Recorded struct {
	File   string
	Record *Record
}

// Find returns the record of each tool module in source, sorted by file. It passes over a file
// by a record's name that is something else's, as IsRecord says, and fails for a record that it
// can't read.
func Find(ctx context.Context, source Files) ([]Recorded, error) {
	files, err := source.Glob(ctx, "**/"+File)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", File, err)
	}

	slices.Sort(files)

	found := make([]Recorded, 0, len(files))

	for _, file := range files {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		if !IsRecord(contents) {
			continue
		}

		record, err := Parse(contents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		found = append(found, Recorded{file, record})
	}

	return found, nil
}

// IsRecord reports whether contents, those of a File, are a tool module's record and not a file
// that something else calls by the same name, as a Helm chart or another tool may. A record says
// in its Header what wrote it, so one with a field that nobody knows is still a record. One that
// lost the Header is a record as long as it can be read as one and says something, so that no
// module is left out, and one that holds only comments or {} is not one.
func IsRecord(contents string) bool {
	for line := range strings.Lines(contents) {
		if strings.TrimRight(line, "\r\n") == headerStart {
			return true
		}
	}

	record, err := Parse(contents)

	return err == nil && !reflect.ValueOf(*record).IsZero()
}
