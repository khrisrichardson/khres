#!/bin/sh
# Prints, as a JSON object, the seconds each module's check job took in the
# last successful run of check.yaml on main, so the plan job can start the
# slowest first. It prints {} when there is no such run. It needs gh with a
# token that can read the repository's actions, and GITHUB_REPOSITORY.
set -eu
repo=${GITHUB_REPOSITORY:?names the repository, as owner/name}
run=$(gh api "repos/$repo/actions/workflows/check.yaml/runs?branch=main&status=success&per_page=1" \
	--jq '.workflow_runs[0].id // empty')
if [ -z "$run" ]; then
	echo '{}'
	exit 0
fi
gh api --paginate "repos/$repo/actions/runs/$run/jobs?per_page=100" --jq '.jobs[]' |
	jq -cs 'map(select(.name | startswith("check (")) | {
		key: (.name | ltrimstr("check (") | rtrimstr(")")),
		value: ((.completed_at | fromdateiso8601) - (.started_at | fromdateiso8601))
	}) | from_entries'
