// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package breaking judges whether a commit that breaks what a consumer uses
// says so: it finds the commits such a check compares, the newest release's,
// HEAD and HEAD's first parent, and reports each break HEAD makes while its
// message is not marked breaking, as package release reads it. What a break is,
// and how one is found, is its caller's: a Dagger interface's, a Go API's.
package breaking

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/release"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// ReleasePattern is the pattern of the tags the release module finds the newest
// release among.
const ReleasePattern = "refs/tags/v*"

// History is the commits a check of breaking changes compares.
type History struct {
	// Previous is the newest release's tag.
	Previous string
	// Release is the commit Previous names.
	Release *core.GitRef
	// Parent is HEAD's first parent, or nil when it has none.
	Parent *core.GitRef
	// Message is HEAD's message, or of a merge, that of the commit it merges in.
	Message string
	// Commit is the hash of the commit Message is of.
	Commit string
}

// shallowFile is the file of a Git directory that lists the commits a shallow
// clone's history stops at. A clone with the whole history has none.
const shallowFile = "shallow"

// Read returns the history of git's HEAD, whose newest release is previous, as
// the release module's plan finds it.
//
// With previous "", the repository has no release, and Read returns nil: with
// no tag at all nothing can break, and run passes, noting that nothing was
// compared. In a shallow clone with no tag it fails, since such a clone
// commonly leaves the tags out and does not say so. With tags, none matching
// ReleasePattern, it fails, naming the pattern, since passing would claim a
// comparison that was not made.
func Read(
	ctx context.Context, run *sarif.Run, git *core.WorkspaceGit, previous string,
) (*History, error) {
	head := git.Head()
	repo := head.AsRepository()

	if previous == "" {
		tags, err := repo.Tags(ctx)
		if err != nil {
			return nil, fmt.Errorf("list tags: %w", err)
		}

		shallow, err := git.Directory().Exists(ctx, shallowFile)
		if err != nil {
			return nil, fmt.Errorf("find whether the clone is shallow: %w", err)
		}

		return nil, unreleased(run, tags, shallow)
	}

	commit, err := Commit(ctx, head)
	if err != nil {
		return nil, err
	}

	sha, err := commit.SHA(ctx)
	if err != nil {
		return nil, fmt.Errorf("read HEAD's hash: %w", err)
	}

	message, err := Message(ctx, head)
	if err != nil {
		return nil, err
	}

	parents, err := head.TargetCommit().ParentSHAs(ctx)
	if err != nil {
		return nil, fmt.Errorf("read HEAD's parents: %w", err)
	}

	h := &History{
		Previous: previous, Release: repo.Tag(previous), Message: message, Commit: sha,
	}
	if len(parents) > 0 {
		h.Parent = repo.Ref(parents[0])
	}

	return h, nil
}

// unreleased fills run for a repository whose tags, all of them, hold no
// release, or returns why the check cannot run, as Read says; shallow is
// whether it is a shallow clone.
func unreleased(run *sarif.Run, tags []string, shallow bool) error {
	if len(tags) > 0 {
		shown := tags[:min(len(tags), 3)]

		return fmt.Errorf("no tag matches %s, by which the newest release is found: "+
			"this repository has %d tags (%s), so nothing was compared",
			ReleasePattern, len(tags), strings.Join(shown, ", "))
	}

	if shallow {
		return errors.New("a shallow clone with no tag, so whether there is a release is " +
			"unknown: fetch the whole history with its tags, as git fetch --unshallow --tags does")
	}

	// It reads no file: what it examined is the repository's tags, the input it
	// declares, as the outcome package's rule for such a check says.
	outcome.Reported(run, outcome.KindGitRefs, "refs/tags")
	run.Results = []*sarif.Result{}
	run.Invocations[0].WithExecutionSuccessful(true).AddToolExecutionNotification(
		sarif.NewNotification().WithLevel("note").
			WithDescriptor(sarif.NewReportingDescriptorReference().WithID("no-release")).
			WithMessage(sarif.NewTextMessage("no tag at all, so no release: " +
				"nothing was compared, and nothing can break")))

	return nil
}

// Judge fills run with each break since h's release that now, those HEAD shows,
// holds and before, those its first parent shows, does not, unless HEAD's
// message is marked breaking, with ! or a BREAKING CHANGE footer. Each is at the
// commit the message is of. A break the parent shows already was judged when it
// landed.
func Judge[B interface {
	comparable
	fmt.Stringer
}](run *sarif.Run, h *History, before, now []B) {
	run.Results = []*sarif.Result{}
	run.Invocations[0].WithExecutionSuccessful(true)

	if change, ok := release.Parse(release.Commit{Message: h.Message}); ok && change.Breaking {
		return
	}

	judged := make(map[B]bool, len(before))
	for _, b := range before {
		judged[b] = true
	}

	for _, b := range now {
		if !judged[b] {
			run.Results = append(run.Results, sarif.NewRuleResult("unmarked-break").
				WithMessage(sarif.NewTextMessage(fmt.Sprintf("%s since %s, but HEAD's "+
					"message is not marked breaking: mark it, with ! or a BREAKING CHANGE "+
					"footer, so the release notes list the break", b, h.Previous))).
				WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
					sarif.NewPhysicalLocation().WithArtifactLocation(
						sarif.NewSimpleArtifactLocation("git:" + h.Commit)))}))
		}
	}
}

// Commit returns the commit head names, or of a merge, its last parent: the
// commit merged in, whose message a squash merge lands.
func Commit(ctx context.Context, head *core.GitRef) (*core.GitCommit, error) {
	commit := head.TargetCommit()

	parents, err := commit.ParentSHAs(ctx)
	if err != nil {
		return nil, fmt.Errorf("read HEAD's parents: %w", err)
	}

	if len(parents) > 1 {
		commit = head.AsRepository().Commit(parents[len(parents)-1])
	}

	return commit, nil
}

// Message returns the message of the commit Commit returns for head.
func Message(ctx context.Context, head *core.GitRef) (string, error) {
	commit, err := Commit(ctx, head)
	if err != nil {
		return "", err
	}

	message, err := commit.Message(ctx)
	if err != nil {
		return "", fmt.Errorf("read HEAD's message: %w", err)
	}

	return message, nil
}
