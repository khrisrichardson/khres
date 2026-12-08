#!/bin/bash
# Writes the cache volumes of a stopped Dagger engine, the --cache-volumes-dir
# in $1, to the tar $2, keeping each file's owner and time, and prints, in
# Markdown, what each volume holds and how much of it is kept. A volume is
# kept whole, but of a Go module cache, one that holds cache/download, only
# its meta.json and the modules it downloaded: Go extracts the rest from them,
# offline, and the extracted sources are most of its size. It runs as root,
# since a container that is not root may own what it wrote to a volume.
set -euo pipefail
dir=${1:?names the cache volumes directory}
tar=${2:?names the tar to write}
parent=$(dirname "$dir")
base=$(basename "$dir")
list=$(mktemp)
rows=$(mktemp)
trap 'rm -f "$list" "$rows"' EXIT
mb() { du -s --block-size=1M "$@" | awk '{ n += $1 } END { print n + 0 }'; }
for vol in "$dir"/v1/volumes/*/; do
	[ -f "$vol/meta.json" ] || continue
	vol=${vol%/}
	rel=$base/${vol#"$dir"/}
	name=$(jq -r '.identity | "\(.namespace) \(.key)"' "$vol/meta.json")
	if [ -d "$vol/fs/cache/download" ]; then
		printf '%s\n%s\n' "$rel/meta.json" "$rel/fs/cache/download" >>"$list"
		kept=$(mb "$vol/meta.json" "$vol/fs/cache/download")
	else
		printf '%s\n' "$rel" >>"$list"
		kept=$(mb "$vol")
	fi
	printf '%s\t%s\t%s\n' "$kept" "$(mb "$vol")" "$name" >>"$rows"
done
if [ -s "$list" ]; then
	tar -C "$parent" --numeric-owner -cpf "$tar" -T "$list"
else
	tar -C "$parent" -cf "$tar" --files-from /dev/null
fi
echo "**Cache volumes:** kept $(mb "$tar") MB, before compression, of $(mb "$dir") MB."
echo
echo "<details><summary>Each volume, the largest kept first</summary>"
echo
echo "| Volume | Kept, MB | Of, MB |"
echo "| :--- | ---: | ---: |"
sort -t "$(printf '\t')" -k1,1nr "$rows" | while IFS="$(printf '\t')" read -r kept all name; do
	echo "| \`$name\` | $kept | $all |"
done
echo
echo "</details>"
