#!/bin/sh
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Prints the URLs, on one line, of the pull requests' runs of check.yaml that a
# push run on main stands on instead of checking again: for each commit from
# BASE, the commit this run checks from, to HEAD, a run that passed, having
# checked that commit's tree from its parent's. From the same tree to the same
# tree, the plan and the reconcile select the same checks and generators, so the
# run would repeat those runs' work; and a check one commit passed and a later
# one does not select still holds. A push brings several commits when a stack of
# pull requests lands at once, or when an earlier push's run gave way to it. A
# pull request's run names what it checked in an artifact,
# checked-<base's tree>-<tree>: trees, since a layer of a stack is checked from
# the branch below it, whose commit main never holds, and since GitHub records
# the head of a pull request, not the merge it checks. It prints nothing when
# some commit has no such run, when BASE is empty, when main's commits since
# BASE are not one line, or when a go.sum changed since BASE or may have: only
# main keeps cache volumes, keyed on every go.sum, so after a change to one, main
# runs its own checks to keep them. It needs gh with a token that can read the
# repository's actions and contents, GITHUB_REPOSITORY, GITHUB_SHA and BASE.
set -eu
repo=${GITHUB_REPOSITORY:?names the repository, as owner/name}
head=${GITHUB_SHA:?names the commit the run checks}
base=${BASE?names the commit the run checks from, or is empty}
if [ -z "$base" ]; then
	exit 0
fi
# On its own, since a pipeline has the status of its last command alone, and a
# failed request would pass for no go.sum changed.
changed=$(gh api --paginate "repos/$repo/compare/$base...$head" --jq '.files[].filename') || exit 0
if printf '%s\n' "$changed" | grep -qE '(^|/)go\.sum$'; then
	exit 0
fi
# Each step from a commit's tree to the next's, as <tree>-<tree>. GitHub lists
# up to 250 commits, oldest first; none when that is not all of them, or when
# one's only parent is not the one before it.
# shellcheck disable=SC2016 # jq's variables, not the shell's
steps=$(gh api "repos/$repo/compare/$base...$head" --jq '
	[.base_commit, .commits[]] as $line
	| select(.status == "ahead" and .total_commits == (.commits | length))
	| [range(1; $line | length) as $i | {parent: $line[$i - 1], commit: $line[$i]}]
	| select(all(.[]; [.commit.parents[].sha] == [.parent.sha]))
	| .[] | "\(.parent.commit.tree.sha)-\(.commit.commit.tree.sha)"')
urls=
for step in $steps; do
	url=
	for run in $(gh api "repos/$repo/actions/artifacts?name=checked-$step" \
		--jq '.artifacts[].workflow_run.id'); do
		url=$(gh api "repos/$repo/actions/runs/$run" --jq 'select(
			.path == ".github/workflows/check.yaml" and
			.event == "pull_request" and
			.conclusion == "success") | .html_url')
		if [ -n "$url" ]; then
			break
		fi
	done
	if [ -z "$url" ]; then
		exit 0
	fi
	urls="$urls${urls:+ }$url"
done
if [ -n "$urls" ]; then
	echo "$urls"
fi
