// Package main is a Dagger module that checks the repository's commits with
// the grammar releases read them by.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"dagger.io/dagger/core"
	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"

	"dagger/conventionalcommits-org-validate/internal/dagger"
)

// ConventionalcommitsOrgValidate checks the repository's commits with the
// grammar releases read them by.
type ConventionalcommitsOrgValidate struct{}

// commitsFiles is what Commits reads: the history it reads HEAD's message
// from, and .conform.yaml, whose copy of the types it holds to the grammar's.
var commitsFiles = workspace.Files{Inputs: []string{conformFile}, History: true}

// conformFile is conform's policy, which lists the types its own header check
// admits besides feat and fix.
const conformFile = ".conform.yaml"

// Commits fails when HEAD's header is not one a release counts.
//
// A release counts a Conventional Commits header that release.Parse reads, of
// a type the release package knows, with a lower-case scope if it has one.
//
// Releases read every commit with that grammar to decide the version and the
// notes, so a header it misreads drops its change from both. It reads HEAD's
// message as its author wrote it, without the suffix a squash merge appends;
// of a merge, such as the one a forge checks a pull request at, the last
// parent's, the commit merged in.
//
// conform reads the header too, for its style rules, and needs the types to
// do so. A .conform.yaml must list the release package's types, so the two
// cannot admit different headers.
// +check
func (*ConventionalcommitsOrgValidate) Commits(ctx context.Context, ws *dagger.Workspace) error {
	if err := conformAgrees(ctx, commitsFiles.Source(ws)); err != nil {
		return err
	}

	message, err := headMessage(ctx, commitsFiles.Git(ws).Head())
	if err != nil {
		return err
	}

	if err := release.Check(message); err != nil {
		return fmt.Errorf("HEAD: %w", err)
	}

	return nil
}

// conformAgrees returns an error when src has a .conform.yaml whose types are
// not the release package's.
func conformAgrees(ctx context.Context, src *core.Directory) error {
	ok, err := src.Exists(ctx, conformFile)
	if err != nil || !ok {
		return err
	}

	contents, err := src.File(conformFile).Contents(ctx)
	if err != nil {
		return err
	}

	got, err := conformTypes(contents)
	if err != nil {
		return fmt.Errorf("%s: %w", conformFile, err)
	}

	if want := withoutDefaults(release.Types); !slices.Equal(got, want) {
		return fmt.Errorf("%s lists the types %s, but releases read %s besides feat and fix",
			conformFile, strings.Join(got, ", "), strings.Join(want, ", "))
	}

	return nil
}

// conformTypes returns the types each commit policy of a .conform.yaml lists,
// sorted and once each.
func conformTypes(contents string) ([]string, error) {
	var policy struct {
		Policies []struct {
			Type string `yaml:"type"`
			Spec struct {
				Conventional struct {
					Types []string `yaml:"types"`
				} `yaml:"conventional"`
			} `yaml:"spec"`
		} `yaml:"policies"`
	}

	if err := yaml.Unmarshal([]byte(contents), &policy); err != nil {
		return nil, err
	}

	var types []string

	for _, p := range policy.Policies {
		if p.Type == "commit" {
			types = append(types, p.Spec.Conventional.Types...)
		}
	}

	slices.Sort(types)

	return slices.Compact(types), nil
}

// withoutDefaults returns types, sorted, without feat and fix, which conform
// admits without being told.
func withoutDefaults(types []string) []string {
	out := slices.DeleteFunc(slices.Clone(types), func(t string) bool {
		return t == "feat" || t == "fix"
	})
	slices.Sort(out)

	return out
}

// headMessage returns the message of the commit head names, or of a merge, its
// last parent's.
func headMessage(ctx context.Context, head *core.GitRef) (string, error) {
	commit := head.TargetCommit()

	parents, err := commit.ParentSHAs(ctx)
	if err != nil {
		return "", fmt.Errorf("read HEAD's parents: %w", err)
	}

	if len(parents) > 1 {
		commit = head.AsRepository().Commit(parents[len(parents)-1])
	}

	message, err := commit.Message(ctx)
	if err != nil {
		return "", fmt.Errorf("read HEAD's message: %w", err)
	}

	return message, nil
}
