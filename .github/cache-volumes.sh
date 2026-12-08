#!/bin/bash
# Keeps a stopped Dagger engine's cache volumes as one cache per namespace, and
# finds which of those a job restores. A volume's namespace is the module that
# mounts it, as mod(<name><path>), or the SDK's own, so the volumes Go's builds
# through the golang module fill are one cache, and a job that never builds
# Go never restores them.
#
#   cache-volumes.sh save <dir> <out>
#     writes, of the --cache-volumes-dir dir, <out>/<slug>.tar for each
#     namespace, keeping each file's owner and time, the slugs to <out>/slugs,
#     and, in Markdown, what each holds and how much of it is kept. A volume is
#     kept whole, but of a Go module cache, one that holds cache/download, only
#     its meta.json and the modules it downloaded: Go extracts the rest from
#     them, offline, and the extracted sources are most of its size. It runs as
#     root, since a container that is not root may own what it wrote.
#
#   cache-volumes.sh keys <skip>
#     prints, as $GITHUB_OUTPUT lines, the slugs and the keys of the newest
#     cache main kept for each namespace, but those of skip, a JSON array of
#     namespaces, as two JSON arrays in the same order.
set -euo pipefail

# The cache keys: dagger-cache-volumes/<slug>/<run>-<attempt>.
prefix=dagger-cache-volumes

# slug returns namespace as it goes in a key and a file name: every run of
# other characters than letters, digits, dots and underscores as one dash.
slug() {
	printf '%s' "$1" | tr -c 'A-Za-z0-9._' '-' | tr -s '-' | sed 's/^-//; s/-$//'
}

mb() { du -s --block-size=1M "$@" | awk '{ n += $1 } END { print n + 0 }'; }

save() {
	local dir=${1:?names the cache volumes directory} out=${2:?names the output directory}
	local parent base lists rows
	parent=$(dirname "$dir")
	base=$(basename "$dir")
	lists=$(mktemp -d)
	rows=$(mktemp)
	trap 'rm -rf "$lists" "$rows"' RETURN
	mkdir -p "$out"
	for vol in "$dir"/v1/volumes/*/; do
		[ -f "$vol/meta.json" ] || continue
		vol=${vol%/}
		local rel=$base/${vol#"$dir"/} namespace key s kept
		namespace=$(jq -r '.identity.namespace' "$vol/meta.json")
		key=$(jq -r '.identity.key' "$vol/meta.json")
		s=$(slug "$namespace")
		if [ -d "$vol/fs/cache/download" ]; then
			printf '%s\n%s\n' "$rel/meta.json" "$rel/fs/cache/download" >>"$lists/$s"
			kept=$(mb "$vol/meta.json" "$vol/fs/cache/download")
		else
			printf '%s\n' "$rel" >>"$lists/$s"
			kept=$(mb "$vol")
		fi
		printf '%s\t%s\t%s\t%s\n' "$kept" "$(mb "$vol")" "$s" "$namespace $key" >>"$rows"
	done
	: >"$out/slugs"
	for list in "$lists"/*; do
		[ -f "$list" ] || continue
		local s
		s=$(basename "$list")
		tar -C "$parent" --numeric-owner -cpf "$out/$s.tar" -T "$list"
		echo "$s" >>"$out/slugs"
	done
	echo "**Cache volumes:** kept $(mb "$out") MB, before compression, of $(mb "$dir") MB, as $(wc -l <"$out/slugs") caches, one per namespace."
	echo
	echo "<details><summary>Each volume, the largest kept first</summary>"
	echo
	echo "| Volume | Cache | Kept, MB | Of, MB |"
	echo "| :--- | :--- | ---: | ---: |"
	sort -t "$(printf '\t')" -k1,1nr "$rows" | while IFS="$(printf '\t')" read -r kept all s name; do
		echo "| \`$name\` | \`$s\` | $kept | $all |"
	done
	echo
	echo "</details>"
}

keys() {
	local skip=${1:?gives the namespaces to skip, as a JSON array}
	local skipped=() newest
	while IFS= read -r namespace; do
		skipped+=("$(slug "$namespace")")
	done < <(jq -r '.[]' <<<"$skip")
	newest=$(gh cache list --ref refs/heads/main --key "$prefix/" --limit 1000 \
		--sort created_at --order desc --json key --jq '[.[].key]')
	jq -r --args '
		($ARGS.positional) as $skip
		# Newest first, so the first key of each slug is its newest.
		| reduce (.[] | split("/") | select(length == 3)) as $k ({};
			if has($k[1]) then . else .[$k[1]] = ($k | join("/")) end)
		| with_entries(select(.key as $s | $skip | index($s) | not))
		| "slugs=\(keys_unsorted | tojson)", "keys=\([.[]] | tojson)"' \
		"${skipped[@]}" <<<"$newest"
}

case ${1:-} in
save)
	shift
	save "$@"
	;;
keys)
	shift
	keys "$@"
	;;
*)
	echo "usage: $0 save <dir> <out> | keys <skip>" >&2; exit 2
	;;
esac
