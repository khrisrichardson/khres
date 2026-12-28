#!/bin/sh
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Prints, as a JSON object, the seconds each check job took in the newest
# successful run of check.yaml on main that ran any, by the job's name in
# parentheses, its module or a shard of it, so the plan job can start the
# slowest first. A run that reused a pull request's checks, or whose
# change affected no module, ran none, so it looks past it. It prints {} when
# none of main's last 20 successful runs ran one. It needs gh with a token that
# can read the repository's actions, and GITHUB_REPOSITORY.
set -eu
repo=${GITHUB_REPOSITORY:?names the repository, as owner/name}
for run in $(gh api "repos/$repo/actions/workflows/check.yaml/runs?branch=main&status=success&per_page=20" \
	--jq '.workflow_runs[].id'); do
	durations=$(gh api --paginate "repos/$repo/actions/runs/$run/jobs?per_page=100" --jq '.jobs[]' |
		jq -cs 'map(select((.name | startswith("check (")) and .conclusion == "success") | {
			key: (.name | ltrimstr("check (") | rtrimstr(")")),
			value: ((.completed_at | fromdateiso8601) - (.started_at | fromdateiso8601))
		}) | from_entries')
	if [ "$durations" != '{}' ]; then
		echo "$durations"
		exit 0
	fi
done
echo '{}'
