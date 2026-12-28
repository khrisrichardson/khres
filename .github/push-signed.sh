#!/bin/bash
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Points <branch> at a copy of HEAD that GitHub signs. GitHub signs a commit
# its API creates for a GitHub App when the request names no author, committer
# or signature of its own, and a commit git makes on a runner has no key to
# sign with. So the copy is made through the API, from HEAD's message and its
# change to its one parent, which the remote holds: each file the change
# writes is uploaded, as a blob, and laid over the parent's tree, as a tree.
# Git names a blob and a tree by their content, so the names the API returns
# are checked against HEAD's own: a copy whose files differ from HEAD's is
# never made. The branch is moved to the copy whatever it held before, as a
# force push would. GH_TOKEN is the App's token; GITHUB_REPOSITORY names the
# repository.
#
#   push-signed.sh <branch>
set -euo pipefail
branch=$1
repo=repos/$GITHUB_REPOSITORY/git
parent=$(git rev-parse HEAD~1)

# The tree's entries: each file HEAD writes, by the blob uploaded for it, and
# each it deletes, by a null blob, as one JSON array.
entries=$(mktemp)
trap 'rm -f "$entries"' EXIT
git diff --raw --no-abbrev --no-renames -z HEAD~1 HEAD |
	while IFS= read -r -d '' meta && IFS= read -r -d '' path; do
		read -r _ mode _ sha status <<<"${meta#:}"
		if [ "$status" = D ]; then
			jq -n --arg path "$path" '{path: $path, mode: "100644", type: "blob", sha: null}'
			continue
		fi
		case $mode in
		100644 | 100755 | 120000) ;;
		*)
			echo "push-signed: $path: mode $mode is no file's" >&2
			exit 1
			;;
		esac
		got=$(git cat-file blob "$sha" | base64 -w0 |
			jq -Rs '{content: ., encoding: "base64"}' |
			gh api "$repo/blobs" --input - --jq .sha)
		if [ "$got" != "$sha" ]; then
			echo "push-signed: $path: uploaded as $got, not $sha" >&2
			exit 1
		fi
		jq -n --arg path "$path" --arg mode "$mode" --arg sha "$sha" \
			'{path: $path, mode: $mode, type: "blob", sha: $sha}'
	done | jq -s . >"$entries"

tree=$(jq -n --arg base "$(git rev-parse "$parent^{tree}")" --slurpfile tree "$entries" \
	'{base_tree: $base, tree: $tree[0]}' |
	gh api "$repo/trees" --input - --jq .sha)
if [ "$tree" != "$(git rev-parse 'HEAD^{tree}')" ]; then
	echo "push-signed: the tree made is $tree, not HEAD's" >&2
	exit 1
fi

made=$(git cat-file commit HEAD | sed '1,/^$/d' |
	jq -Rs --arg tree "$tree" --arg parent "$parent" \
		'{message: ., tree: $tree, parents: [$parent]}' |
	gh api "$repo/commits" --input - --jq '"\(.sha) \(.verification.verified)"')
read -r commit verified <<<"$made"
if [ "$verified" != true ]; then
	echo "push-signed: $commit is not signed" >&2
	exit 1
fi

if gh api "$repo/ref/heads/$branch" --silent 2>/dev/null; then
	gh api -X PATCH "$repo/refs/heads/$branch" -f sha="$commit" -F force=true --silent
else
	gh api "$repo/refs" -f ref="refs/heads/$branch" -f sha="$commit" --silent
fi
echo "$branch: $commit, signed"
