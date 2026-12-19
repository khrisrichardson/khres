// Package main is a Dagger module that checks the repository's commits with
// the grammar releases read them by.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"dagger.io/dagger/core"
	"go.yaml.in/yaml/v3"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"

	"dagger/conventionalcommits-org-validate/internal/dagger"
	"dagger/conventionalcommits-org-validate/internal/dagger/clients/wolfi"
)

// ConventionalcommitsOrgValidate checks the repository's commits with the
// grammar releases read them by.
type ConventionalcommitsOrgValidate struct{}

// commitsFiles is what Commits reads: the history it reads HEAD's message and
// changes from, and .conform.yaml, whose copy of the types it holds to the
// grammar's.
var commitsFiles = declaration.Files{Inputs: []string{conformFile}, History: true}

// conformFile is conform's policy, which lists the types its own header check
// admits besides feat and fix.
const conformFile = ".conform.yaml"

// decisionRecords are the decision records, wherever the workspace keeps them:
// each a Markdown file named by its number and title, such as
// 0001-record-architecture-decisions.md, as adr-tools and MADR name them. A
// numbered file with no Decision section never counts as changing one.
const decisionRecords = "**/[0-9][0-9][0-9][0-9]-*.md"

// Commits fails when HEAD's message breaks the grammar releases read it by.
//
// It fails when HEAD's header is not one a release counts, when git reads a
// trailer the grammar does not know or misses one, or when HEAD changes a
// decision without saying why.
//
// A release counts a Conventional Commits header that release.Parse reads, of
// a type the release package knows, with a lower-case scope if it has one.
// Releases read every commit with that grammar to decide the version and the
// notes, so a header it misreads drops its change from both. It reads HEAD's
// message as its author wrote it, without the suffix a squash merge appends;
// of a merge, such as the one a forge checks a pull request at, the last
// parent's, the commit merged in.
//
// Its trailers are read with git interpret-trailers --parse, so they are the
// ones git and every tool on it read, and held to release.CheckTrailers. A
// commit that changes a decision record's Decision section carries a
// Decision-Reason and a Link to the issue that decided it, as
// release.CheckDecisionReason holds. The change is HEAD's against its first
// parent: of a merge, everything the merge brings in.
//
// conform reads the header too, for its style rules, and needs the types to
// do so: it reads the description for its imperative and case rules only under
// its conventional policy, which also checks the type. A .conform.yaml must
// list the release package's types, so the two cannot admit different headers.
//
// Of a merge, it also fails when the commit merged in brings more than one
// commit onto the first parent: a pull request, checked at the merge a forge
// makes of it, must hold one commit, so that a squash merge lands that
// commit's message, the one these checks read, rather than the pull request's
// title, which none reads. A commit with one parent, such as a push to main,
// has no base to count from, and passes.
// +check
func (*ConventionalcommitsOrgValidate) Commits(ctx context.Context, ws *dagger.Workspace) error {
	if err := conformAgrees(ctx, commitsFiles.Source(ws)); err != nil {
		return err
	}

	head := commitsFiles.Git(ws).Head()

	message, err := headMessage(ctx, head)
	if err != nil {
		return err
	}

	trailers, err := readTrailers(ctx, message)
	if err != nil {
		return err
	}

	changed, err := changedDecisions(ctx, head.TargetCommit())
	if err != nil {
		return err
	}

	merged, err := mergedCommits(ctx, head)
	if err != nil {
		return err
	}

	if err := errors.Join(checkMessage(message, trailers, changed), oneCommit(merged)); err != nil {
		return fmt.Errorf("HEAD: %w", err)
	}

	return nil
}

// checkMessage returns an error unless message, whose trailers git reads as
// trailers, meets the grammar, and says why it changes the Decision section of
// each record in changed, if any.
func checkMessage(message string, trailers []release.Trailer, changed []string) error {
	errs := []error{release.Check(message), release.CheckTrailers(message, trailers)}
	if len(changed) > 0 {
		if err := release.CheckDecisionReason(trailers); err != nil {
			errs = append(errs, fmt.Errorf("it changes the Decision section of %s: %w",
				strings.Join(changed, ", "), err))
		}
	}

	return errors.Join(errs...)
}

// readTrailers returns the trailers git reads from message.
func readTrailers(ctx context.Context, message string) ([]release.Trailer, error) {
	const file = "/message"

	parsed, err := wolfi.New().Container(wolfi.WolfiContainerOpts{
		Packages: wolfiPackages, Lock: wolfiLock(),
	}).
		WithNewFile(file, message).
		WithExec([]string{"git", "interpret-trailers", "--parse", file}).
		Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("read HEAD's trailers: %w", declaration.Explain(err))
	}

	return release.ParseTrailers(parsed)
}

// changedDecisions returns the decision records whose Decision section commit
// changes from its first parent's, sorted. A record commit adds holds a
// decision made, not one changed, so it needs no reason: only the records
// commit modifies are compared.
func changedDecisions(ctx context.Context, commit *core.GitCommit) ([]string, error) {
	changes := commit.Changes().Filter(core.ChangesetFilterOpts{Include: []string{decisionRecords}})

	paths, err := changes.ModifiedPaths(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the decision records HEAD changes: %w", err)
	}

	var changed []string

	for _, p := range paths {
		before, err := changes.Before().File(p).Contents(ctx)
		if err != nil {
			return nil, err
		}

		after, err := changes.After().File(p).Contents(ctx)
		if err != nil {
			return nil, err
		}

		if decisionSection(before) != decisionSection(after) {
			changed = append(changed, p)
		}
	}

	slices.Sort(changed)

	return changed, nil
}

// decisionSection returns the Decision section of a decision record: the lines
// from its "## Decision" heading to the next heading of the same level or the
// end, or "" when it has none.
func decisionSection(record string) string {
	var (
		section []string
		in      bool
	)

	for line := range strings.SplitSeq(record, "\n") {
		if strings.HasPrefix(line, "## ") {
			in = strings.TrimSpace(line) == "## Decision"
		}

		if in {
			section = append(section, line)
		}
	}

	return strings.Join(section, "\n")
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

	// Lenient: conform owns .conform.yaml's keys, and this reads only the commit types.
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

// mergedCommits returns how many commits, up to two, the last parent of the
// merge head names brings onto its first parent, or 0 when head names no merge.
func mergedCommits(ctx context.Context, head *core.GitRef) (int, error) {
	parents, err := head.TargetCommit().ParentSHAs(ctx)
	if err != nil {
		return 0, fmt.Errorf("read HEAD's parents: %w", err)
	}

	if len(parents) < 2 {
		return 0, nil
	}

	repo := head.AsRepository()

	commits, err := repo.Ref(parents[len(parents)-1]).Log(ctx, core.GitRefLogOpts{
		Limit: 2, Base: repo.Ref(parents[0]),
	})
	if err != nil {
		return 0, fmt.Errorf("list the commits HEAD merges: %w", err)
	}

	return len(commits), nil
}

// oneCommit returns an error when a merge brings merged commits, more than one,
// onto its first parent: a squash merge would land them under the pull
// request's title, which no check reads.
func oneCommit(merged int) error {
	if merged > 1 {
		return errors.New("it merges more than one commit, which a squash merge would land " +
			"under the pull request's title, a header nothing checks: squash them into one")
	}

	return nil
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
