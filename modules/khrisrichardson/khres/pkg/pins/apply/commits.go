// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// action looks up the commit e offers of a GitHub Action or a Dagger module, whose
// version is its commit, among the tags of the Git repository at address. A forge may
// serve a commit that only a fork holds under the name of the repository it was forked
// from, so one that no tag names is refused. A commit alone has no order, so the newest
// version that tags it gives it one. What a pin uses may have moved or gone in the new
// version, so each path of pins is looked up there too.
func (ask *Lookups) action(
	ctx context.Context, e *entry, pins []marker.Pin, address string,
) (rule, message string, err error) {
	if e.offered.NewValue != e.offered.NewDigest {
		return RuleCommit, fmt.Sprintf("%s is pinned by its commit alone, and the report offers %s at %q",
			e.purl, e.offered.NewValue, e.offered.NewDigest), nil
	}

	tags, err := ask.Tags(ctx, address)
	if err != nil {
		return "", "", fmt.Errorf("list the tags of %s: %w", e.purl, err)
	}

	was, now := tagsAt(tags, e.version), tagsAt(tags, e.offered.NewValue)
	if len(now) == 0 {
		return RuleMissing, fmt.Sprintf("no tag of %s names commit %s, which the report offers: it may "+
			"be of a fork", e.purl, e.offered.NewValue), nil
	}

	wasOf, before := newestOf(was)
	nowOf, after := newestOf(now)

	switch {
	case before == "":
		return RuleOrder, fmt.Sprintf("whether %s is newer is unknown: no tag of %s with a version "+
			"names commit %s, which is pinned: move the pin by hand", e.offered.NewValue, e.purl,
			e.version), nil
	case after == "" || wasOf != nowOf:
		return RuleOrder, fmt.Sprintf("whether %s is newer than %s is unknown: the tags of %s that "+
			"name it, %q, have no version to compare with %s: move the pin by hand",
			e.offered.NewValue, e.version, e.purl, now, wasOf+before), nil
	case semver.Compare(after, before) <= 0:
		return RuleDowngrade, fmt.Sprintf("the report offers %s, which is %s of %s, and the pin is at "+
			"%s: to downgrade, edit the pin by hand", e.offered.NewValue, nowOf+after, e.purl,
			wasOf+before), nil
	}

	if ask.Outside != nil {
		if outside := ask.Outside(pins); outside != nil {
			if why := outside(after); why != "" {
				return RulePolicy, fmt.Sprintf("%s, %s, waits: %s", e.offered.NewValue, nowOf+after, why), nil
			}
		}
	}

	return ask.paths(ctx, e, pins, address, nowOf+after)
}

// paths looks up what pins, those e is about, use in the Git repository at address, at the
// commit e offers, which is version.
func (ask *Lookups) paths(
	ctx context.Context, e *entry, pins []marker.Pin, address, version string,
) (rule, message string, err error) {
	if ask.Uses == nil {
		return "", "", nil
	}

	var used []string

	for i := range pins {
		if pins[i].Path != "" {
			used = append(used, pins[i].Path)
		}
	}

	slices.Sort(used)

	var gone []string

	for _, path := range slices.Compact(used) {
		has, err := ask.Uses(ctx, address, e.offered.NewDigest, path)
		if err != nil {
			return "", "", fmt.Errorf("look up %s in %s of %s: %w", path, version, e.purl, err)
		}

		if !has {
			gone = append(gone, path)
		}
	}

	if len(gone) > 0 {
		return RulePath, fmt.Sprintf("%s of %s, commit %s, has no GitHub Action, workflow or Dagger "+
			"module at %s: it moved or was removed, so find out where it is now, then write its "+
			"new path and commit in the pin by hand", version, e.purl, e.offered.NewDigest,
			strings.Join(gone, " and ")), nil
	}

	return "", "", nil
}

// tagsAt returns those of tags, commits by tag, that name commit, sorted.
func tagsAt(tags map[string]string, commit string) []string {
	var at []string

	for tag, of := range tags {
		if of == commit {
			at = append(at, tag)
		}
	}

	slices.Sort(at)

	return at
}

// newestOf returns the newest version among tags, and the name before it, as versionOf
// reads them, or no version when none has one. A tag that moves to each release, as v7
// does, reads as the oldest of its line, so one of a full version beside it wins.
func newestOf(tags []string) (name, version string) {
	for _, tag := range tags {
		if of, v := versionOf(tag); v != "" && (version == "" || semver.Compare(v, version) > 0) {
			name, version = of, v
		}
	}

	return name, version
}

// branch looks up the commit e offers of the branch its version names, in the Git
// repository at address. The branch may have gained commits since the report was
// written, so the commit need only be on it. The pinned commit must come before it:
// when it does not, the branch was rewritten. A name that is a tag's, or no branch's, is
// a release's tag, which does not move. What a pin uses must be at its path there too, as
// action says.
func (ask *Lookups) branch(
	ctx context.Context, e *entry, pins []marker.Pin, address string,
) (rule, message string, err error) {
	name, offered := e.version, e.offered.NewDigest

	if e.offered.NewValue != name {
		return RuleOrder, fmt.Sprintf("%s is pinned at a commit of branch %s, and the report offers "+
			"%s: to leave the branch, edit the pin by hand", e.purl, name, e.offered.NewValue), nil
	}

	_, isTag, err := ask.Commit(ctx, address, name)
	if err != nil {
		return "", "", fmt.Errorf("look up tag %s: %w", name, err)
	}

	head, isBranch, err := ask.Branch(ctx, address, name)

	switch {
	case err != nil:
		return "", "", fmt.Errorf("look up branch %s: %w", name, err)
	case isTag || !isBranch:
		rule, message = movedTag(e)

		return rule, message, nil
	}

	for _, of := range []struct{ descendant, ancestor, rule, message string }{
		{head, offered, RuleCommit, fmt.Sprintf("commit %q, which the report offers, is not on branch "+
			"%s of %s", offered, name, e.purl)},
		{offered, e.digest, RuleMoved, fmt.Sprintf("commit %s, which the report offers of branch %s of "+
			"%s, does not come after %s, which is pinned: it is older, or the branch was rewritten, so "+
			"find out why, then move the pin by hand", offered, name, e.purl, e.digest)},
	} {
		has, err := ask.Contains(ctx, address, of.descendant, of.ancestor)
		if err != nil {
			return "", "", fmt.Errorf("compare commits of branch %s: %w", name, err)
		}

		if !has {
			return of.rule, of.message, nil
		}
	}

	return ask.paths(ctx, e, pins, address, "branch "+name)
}
