// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"strings"

	"dagger.io/dagger/core"
	"github.com/siderolabs/importvet/pkg/importvet"
	"go.yaml.in/yaml/v3"
)

// allKnown returns known's error for the first of files, rule files of src, that
// has one.
func allKnown(ctx context.Context, src *core.Directory, files []string) error {
	for _, file := range files {
		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}

		if err := known(file, contents); err != nil {
			return err
		}
	}

	return nil
}

// known returns an error naming each key of contents, the rule file at file,
// that importvet's own configuration type does not have. importvet decodes a
// rule file into that type and ignores such a key without a word, so a
// misspelled one would leave a rule that says less than it was written to. An
// empty file has none: importvet itself says what is wrong with it.
//
// The type is of the importvet this module requires, which moves apart from the
// one the check runs, so for a while the two may know different keys. The error
// names the version whose type refused the key.
func known(file, contents string) error {
	decoder := yaml.NewDecoder(strings.NewReader(contents))
	decoder.KnownFields(true)

	var rules importvet.Config
	if err := decoder.Decode(&rules); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("importvet %s does not know the configuration: %s: %w",
			configVersion(), file, err)
	}

	return nil
}

// configVersion returns the version of importvet this module is built with, by
// the running binary's own record of it.
func configVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/siderolabs/importvet" {
				return dep.Version
			}
		}
	}

	return "of an unknown version"
}
