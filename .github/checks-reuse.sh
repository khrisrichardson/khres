#!/bin/sh
# Prints the URL of a pull request's run of check.yaml that a push run on main
# stands on instead of checking again: a run that passed, having checked HEAD's
# tree from BASE, the commit this run checks from. From the same commit to the
# same tree, the plan and the reconcile reach the same checks and generators,
# so the run would repeat that run's work. A pull request's run names what it
# checked in an artifact, checked-<base>-<tree>, since GitHub records the
# head of a pull request, not the merge it checks. It prints nothing when no
# such run passed, when BASE is empty, or when a go.sum changed since BASE:
# only main keeps cache volumes, keyed on every go.sum, so after a change to
# one, main runs its own checks to keep them. It needs gh with a token that
# can read the repository's actions and contents, git in a checkout of HEAD,
# GITHUB_REPOSITORY, GITHUB_SHA and BASE.
set -eu
repo=${GITHUB_REPOSITORY:?names the repository, as owner/name}
head=${GITHUB_SHA:?names the commit the run checks}
base=${BASE?names the commit the run checks from, or is empty}
if [ -z "$base" ]; then
	exit 0
fi
if gh api --paginate "repos/$repo/compare/$base...$head" --jq '.files[].filename' |
	grep -qE '(^|/)go\.sum$'; then
	exit 0
fi
tree=$(git rev-parse "$head^{tree}")
for run in $(gh api "repos/$repo/actions/artifacts?name=checked-$base-$tree" \
	--jq '.artifacts[].workflow_run.id'); do
	url=$(gh api "repos/$repo/actions/runs/$run" --jq 'select(
		.path == ".github/workflows/check.yaml" and
		.event == "pull_request" and
		.conclusion == "success") | .html_url')
	if [ -n "$url" ]; then
		echo "$url"
		exit 0
	fi
done
