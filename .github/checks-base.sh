#!/bin/sh
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Prints the commit a run of check.yaml on a push to main checks from: the
# commit of main's last successful run, so a push covers what changed since
# main last passed, however many pushes came between, and whether their runs
# failed or gave way to a later push. It prints nothing, for every check and
# every generator, when there is no such run, or when its commit is not one
# HEAD descends from, as after a force push. It needs gh with a token that can
# read the repository's actions and contents, GITHUB_REPOSITORY and
# GITHUB_SHA.
set -eu
repo=${GITHUB_REPOSITORY:?names the repository, as owner/name}
head=${GITHUB_SHA:?names the commit the run checks}
green=$(gh api "repos/$repo/actions/workflows/check.yaml/runs?branch=main&status=success&per_page=1" \
	--jq '.workflow_runs[0].head_sha // empty')
if [ -z "$green" ]; then
	exit 0
fi
# ahead: head descends from green; identical: they are one commit.
status=$(gh api "repos/$repo/compare/$green...$head" --jq .status)
case $status in
ahead | identical) echo "$green" ;;
esac
