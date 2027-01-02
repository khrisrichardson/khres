#!/bin/bash
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Keeps a stopped Dagger engine's cache volumes as one cache per namespace, and
# finds which of those a job restores. A volume's namespace is the module that
# mounts it, as mod(<name><path>), or the SDK's own, so the volumes Go's builds
# through the golang module fill are one cache, and a job that never builds
# Go never restores them. Each cache names the job that saved it: the
# reconcile, which builds the most of what every job builds, or a check job
# whose own checks fill a namespace, as golangci-lint fills its analysis
# cache. A Go build cache is a cache of its own, <slug>.go-build beside the
# rest of its namespace's <slug>, so a check job keeps of it its working set:
# the entries its builds read or wrote, as Go marks them, which it restores
# in place of the reconcile's whole Go build cache, a fifth or less of it for
# the longest jobs. A miss only rebuilds: Go names an entry by what it holds.
#
#   cache-volumes.sh save <dir> <out> <own> [<restored> <grown> [<keep>]]
#     writes, of the --cache-volumes-dir dir, <out>/<slug>.tar.zst for each
#     namespace, keeping each file's owner and time, the slugs to <out>/slugs,
#     and, in Markdown, what each holds and how much of it is kept. A volume is
#     kept whole, but of a Go module cache, one that holds cache/download, only
#     its meta.json and the modules it downloaded: Go extracts the rest from
#     them, offline, and the extracted sources are most of its size. A job
#     starts with no extracted source, so those there are at its end are of
#     the modules it used. It writes no cache a tenth or less of which changed since the job's own
#     last one, whose MB own lists by slug, as the dagger action restored it:
#     what was written since, and what is gone. The runs on main change most
#     caches by a few percent, too little to compress and push a new copy
#     for. What it leaves out is built again, and counts toward the next
#     save. With
#     restored, what sizes printed when the job started, it writes only the
#     namespaces that grew by at least grown MB beyond that, and with keep, a
#     JSON array of namespaces, only those of keep. With TRIM=true, for a run
#     that builds all of main, it keeps of a Go build cache only the entries
#     the job used, since the Unix time in the file STARTED_FILE names: the
#     cache for main as it stands, where Go keeps five days of builds, older
#     mains' among them. Of a Go module cache it keeps only the modules the
#     job used, and a check job keeps its own of one anew, grown or not. A
#     volume that the job never mounted, as its meta.json says, it drops whole:
#     golangci-lint's analysis of an earlier set of linters, say, which has a
#     volume of its own. A cache of nothing else is written empty, in place of
#     the one every later job would restore. A run that builds only what a
#     change affects keeps every entry, module and volume, so its builds add to
#     the cache until the next full run.
#     With a SAVER other than the reconcile, a check job, it keeps of each Go
#     build cache, grown or not and its own or not, only the entries the job
#     used, its working set: the dagger action marks every entry it restores
#     from the reconcile unused for two hours, and with trim those of the
#     job's own set as well, else it marks them used, so a narrower run adds
#     to the set and the nightly run makes it exact. Each cache also holds, as
#     dagger-cache-sizes/<saver>/<slug>, with SAVER the job saving it, the MB
#     it keeps, as du measures them, so a restore reads its size rather than
#     measure all it unpacked. It runs as root, since a container that is not
#     root may own what it wrote.
#
#   cache-volumes.sh sizes <dir>
#     prints each namespace's slug and the MB save would keep of it, for a
#     restore of a cache that holds no size.
#
#   cache-volumes.sh publish <dir> <repository>
#     pushes each <dir>/cache-volumes-<saver>/<slug>.tar.zst to the OCI
#     repository, as the one layer of the image tagged <saver>--<slug>, which
#     it replaces, and prints, in Markdown, what it pushed and how long each
#     took. A slug holds no two dashes in a row, so the tag names both. crane
#     pushes them, several at once, at the version the go-containerregistry module requires,
#     which Go checks against its checksum database. It logs in to the
#     registry with GH_TOKEN when that is set.
#
#   cache-volumes.sh clean <repository>
#     deletes from the ghcr.io repository every image that has no tag and was
#     pushed more than a day ago: publish moves a tag to the image it pushes,
#     and ghcr.io keeps the one before it for good. It runs before publish, so
#     that a job still downloading what publish replaces can finish. An image
#     that has a tag stays. It prints, in Markdown, how many it deleted. gh
#     reads the token from GH_TOKEN, and GitHub can restore for 30 days what
#     it deleted.
#
#   cache-volumes.sh restore <repository> <out> <skip> <savers> [<own>]
#     downloads the caches a job starts from, of those publish pushed to the
#     OCI repository, each to <out>/<saver>/<slug>.tar.zst: of every namespace
#     but those of skip, a JSON array, the reconcile's, and the own of each of
#     savers, a JSON array of the jobs that saved them. A job unpacks the
#     reconcile's first and lays its own over them, as a job that runs some
#     items of several shards lays each shard's; of a Go build cache, a job
#     with a working set of its own restores that alone, not the reconcile's.
#     With own true, it downloads none when no saver, nor another shard of its
#     job, kept a cache of its own: such a job builds less than the
#     reconcile's caches take to restore. With own alone, it downloads only
#     the caches the savers kept, for a job that runs before anything says
#     which of the reconcile's it has a use for. skopeo, which GitHub's runners hold,
#     lists the tags and downloads several caches at once, each checked
#     against its digest. It needs no login, since the repository is public.
#     A cache only saves time, so one it cannot download starts cold, with a
#     warning.
set -euo pipefail

# The saver of the caches every job starts from.
reconcile=reconcile

# slug returns namespace as it goes in a key and a file name: every run of
# other characters than letters, digits, dots and underscores as one dash.
slug() {
	printf '%s' "$1" | tr -c 'A-Za-z0-9._' '-' | tr -s '-' | sed 's/^-//; s/-$//'
}

mb() { du -s --block-size=1M "$@" | awk '{ n += $1 } END { print n + 0 }'; }

# kept prints the MB, as du measures them, of what the list whole names under
# parent, each path and all it holds, then the MB of it written since the job
# unpacked what it restored, tab separated. A file's birth tells that, since
# Go and the dagger action set its other times; stat gives it, 0 when it is
# not known, which counts as written since, and find does not.
kept() {
	local parent=$1 whole=$2 since=$3
	(
		cd "$parent"
		tr '\n' '\0' <"$whole" | find -files0-from - -print0 | xargs -0 -r stat -c '%W %b'
	) | awk -v since="$since" '
		{ n += $2; if ($1 == 0 || $1 >= since) new += $2 }
		END { m = 512 / 1048576; printf "%d\t%d\n", n * m, new * m }'
}

# gocache reports whether the volume vol holds a Go build cache, by the README
# Go writes in one.
gocache() {
	grep -qs 'Go build system' "$1/fs/README"
}

# trim deletes, of the Go build cache in the volume vol, every entry no build of
# the job used, since started, a Unix time, and prints the MB it keeps and the
# MB there were, tab separated. Go marks an entry used, by its time, at most
# once an hour, so an entry marked in the hour before the job may be one it
# used, and stays.
trim() {
	local vol=$1 started=$2 entries
	entries=$(mktemp)
	find "$vol/fs" -mindepth 2 -maxdepth 2 -type f -name '*-[ad]' -printf '%T@\t%s\t%p\n' >"$entries"
	awk -F '\t' -v since=$((started - 3600)) '
		{ all += $2; if ($1 >= since) kept += $2; else print $3 > "/dev/stderr" }
		END { m = 1048576; printf "%d\t%d\n", kept / m, all / m }' "$entries" 2> >(xargs -r -d '\n' rm -f)
	rm -f "$entries"
}

# idle reports whether the engine last mounted the volume vol before since, a
# Unix time. One whose meta.json gives no time counts as used.
idle() {
	local used
	used=$(jq -er '.lastUsedAt' "$1/meta.json" 2>/dev/null) &&
		used=$(date -d "$used" +%s 2>/dev/null) && [ "$used" -lt "$2" ]
}

# modules reports whether the volume vol holds a Go module cache.
modules() {
	[ -d "$1/fs/cache/download" ]
}

# trimmodules deletes, of the Go module cache in the volume vol, the zip of
# every module version the job did not use, and prints the MB of the zips it
# keeps and of those there were, tab separated. The dagger action restores no
# extracted source, and Go extracts a version when a build first reads it, to
# <module>@<version> beside cache, by the names the zip has under
# cache/download. A version's go.mod stays: Go reads it without the rest, to
# resolve what a module requires.
trimmodules() {
	local fs=$1/fs size zip version all=0 kept=0
	while IFS=$'\t' read -r size zip; do
		all=$((all + size))
		version=${zip##*/@v/}
		if [ -d "$fs/${zip%/@v/*}@${version%.zip}" ]; then
			kept=$((kept + size))
		else
			rm -f "$fs/cache/download/$zip" "$fs/cache/download/${zip}hash"
		fi
	done < <(find "$fs/cache/download" -type f -path '*/@v/*.zip' -printf '%s\t%P\n')
	printf '%d\t%d\n' $((kept / 1048576)) $((all / 1048576))
}

# volumes prints, of each volume of the --cache-volumes-dir dir, a line of the
# MB kept of it, its MB, its namespace's slug and its namespace and key, and
# writes to lists/<slug> what of it a cache keeps, relative to dir's parent.
volumes() {
	local dir=$1 lists=$2 base vol
	base=$(basename "$dir")
	for vol in "$dir"/v1/volumes/*/; do
		[ -f "$vol/meta.json" ] || continue
		vol=${vol%/}
		local rel=$base/${vol#"$dir"/} namespace key s kept all
		namespace=$(jq -r '.identity.namespace' "$vol/meta.json")
		key=$(jq -r '.identity.key' "$vol/meta.json")
		s=$(slug "$namespace")
		# A Go build cache is a cache of its own, which a check job keeps its
		# working set of.
		if gocache "$vol"; then
			s=$s.go-build
		fi
		all=$(mb "$vol")
		# A whole volume is walked once: it is all kept.
		if modules "$vol"; then
			printf '%s\n%s\n' "$rel/meta.json" "$rel/fs/cache/download" >>"$lists/$s"
			kept=$(mb "$vol/meta.json" "$vol/fs/cache/download")
		else
			printf '%s\n' "$rel" >>"$lists/$s"
			kept=$all
		fi
		printf '%s\t%s\t%s\t%s\n' "$kept" "$all" "$s" "$namespace $key"
	done
}

# sizes prints, of the --cache-volumes-dir dir, each namespace's slug and the
# MB a cache of it keeps, as save measures them.
sizes() {
	local dir=${1:?names the cache volumes directory} lists
	lists=$(mktemp -d)
	trap 'rm -rf "$lists"' RETURN
	volumes "$dir" "$lists" | awk -F '\t' '{ n[$3] += $1 } END { for (s in n) print s, n[s] }'
}

save() {
	local dir=${1:?names the cache volumes directory} out=${2:?names the output directory}
	local last=${3:?names the file that lists the caches of its own the job restored}
	local restored=${4:-} grown=${5:-0} keep=${6:-}
	# When the job had unpacked what it restored: the file's own time.
	local unpacked
	unpacked=$(stat -c %Y "$last")
	# With TRIM, or for a check job, when the job started, which the dagger
	# action records: the entries a build used since are this job's.
	local started='' checking=''
	if [ "${SAVER:-$reconcile}" != "$reconcile" ]; then
		checking=true
	fi
	if [ "${TRIM:-false}" = true ] || [ -n "$checking" ]; then
		started=$(cat "${STARTED_FILE:?names the file that holds when the job started}")
	fi
	local parent lists rows namespaces
	local -A keeps=()
	local own
	if [ -n "$keep" ]; then
		while IFS= read -r own; do
			keeps[$(slug "$own")]=1
		done < <(jq -r '.[]' <<<"$keep")
	fi
	parent=$(dirname "$dir")
	lists=$(mktemp -d)
	rows=$(mktemp)
	namespaces=$(mktemp)
	local trimmed whole mounted
	trimmed=$(mktemp)
	whole=$(mktemp)
	mounted=$(mktemp)
	trap 'rm -rf "$lists" "$rows" "$namespaces" "$trimmed" "$whole" "$mounted"' RETURN
	mkdir -p "$out"
	volumes "$dir" "$lists" >"$rows"
	: >"$out/slugs"
	local total=0
	for list in "$lists"/*; do
		[ -f "$list" ] || continue
		local s now was=-
		s=$(basename "$list")
		now=$(awk -F '\t' -v s="$s" '$3 == s { n += $1 } END { print n + 0 }' "$rows")
		if [ -n "$restored" ]; then
			was=$(awk -v s="$s" '$1 == s { print $2 }' "$restored" 2>/dev/null)
			was=${was:-0}
		fi
		# A check job keeps its working set of every Go build cache.
		local working=
		if [ -n "$checking" ] && [[ $s == *.go-build ]]; then
			working=true
		fi
		if [ -z "$working" ] && [ -n "$keep" ] && [ -z "${keeps[$s]:-}" ]; then
			printf '%s\t%s\t%s\tno, not its own\n' "$s" "$was" "$now" >>"$namespaces"
			continue
		fi
		local had
		had=$(awk -v s="$s" '$1 == s { print $2 }' "$last")
		# A full run keeps a job's own Go module cache anew, so that it too
		# loses the modules the job no longer uses, and a cache of its own with
		# a volume it never mounted, to lose that.
		local anew='' rel vol
		if [ "${TRIM:-false}" = true ] && [ -n "$had" ]; then
			if grep -q '/fs/cache/download$' "$list"; then
				anew=true
			fi
			: >"$mounted"
			while IFS= read -r rel; do
				vol=$parent/${rel%/meta.json}
				if idle "${vol%/fs/cache/download}" "$started"; then
					anew=true
				else
					echo "$rel" >>"$mounted"
				fi
			done <"$list"
			cp "$mounted" "$list"
		fi
		if [ -z "$working" ] && [ -z "$anew" ] && [ -n "$restored" ]; then
			if [ $((now - was)) -lt "$grown" ]; then
				printf '%s\t%s\t%s\tno\n' "$s" "$was" "$now" >>"$namespaces"
				continue
			fi
		fi
		: >"$whole"
		while IFS= read -r rel; do
			vol=$parent/$rel
			if [ -n "$started" ] && [ -d "$vol" ] && gocache "$vol"; then
				printf '%s\t%s\n' "$s" "$(trim "$vol" "$started")" >>"$trimmed"
			elif [ "${TRIM:-false}" = true ] && [[ $rel == */fs/cache/download ]]; then
				printf '%s\t%s\n' "$s" "$(trimmodules "${vol%/fs/cache/download}")" >>"$trimmed"
			fi
			echo "$rel" >>"$whole"
		done <"$list"
		local size=dagger-cache-sizes/${SAVER:-$reconcile}/$s mbs new changed
		IFS=$'\t' read -r mbs new < <(kept "$parent" "$whole" "$unpacked")
		if [ -n "$had" ]; then
			# What was written, and what of the last one is gone.
			changed=$((had - (mbs - new)))
			changed=$((new + (changed < 0 ? -changed : changed)))
			if [ $((changed * 10)) -le "$had" ]; then
				printf '%s\t%s\t%s\tno, %s MB of %s changed\n' "$s" "$was" "$now" "$changed" "$had" >>"$namespaces"
				continue
			fi
		fi
		mkdir -p "$(dirname "$parent/$size")"
		echo "$mbs" >"$parent/$size"
		echo "$size" >>"$whole"
		# One stream, compressed on every core: each path of whole with all it
		# holds. A window of 128 MB, the most zstd unpacks without a flag,
		# finds what Go build cache entries share, which takes a fifth off.
		tar -C "$parent" --numeric-owner -cpf - -T "$whole" |
			zstd -q -9 --long=27 -T0 -f -o "$out/$s.tar.zst"
		total=$((total + mbs))
		echo "$s" >>"$out/slugs"
		printf '%s\t%s\t%s\tyes\n' "$s" "$was" "$now" >>"$namespaces"
	done
	echo "**Cache volumes:** kept $total MB, $(mb "$out") MB compressed, of $(mb "$dir") MB, as $(wc -l <"$out/slugs") caches, one per namespace."
	echo
	if [ -n "$keep" ]; then
		echo "A namespace is kept only when it is of the job's module or of its own clients."
		echo
	fi
	if [ -n "$restored" ]; then
		echo "A namespace is kept when it grew by at least $grown MB beyond what this job restored."
		echo
	fi
	if [ -n "$checking" ]; then
		echo "Of every Go build cache, the job keeps its working set, the entries its builds used."
		echo
	fi
	echo "A cache is kept when more than a tenth of the job's own last one changed."
	echo
	echo "| Cache | Restored, MB | Now, MB | Kept |"
	echo "| :--- | ---: | ---: | :--- |"
	sort -t "$(printf '\t')" -k3,3nr "$namespaces" | while IFS="$(printf '\t')" read -r s was now kept; do
		echo "| \`$s\` | $was | $now | $kept |"
	done
	echo
	if [ -s "$trimmed" ]; then
		echo "Of each Go build cache, the MB of the entries this run's builds used, and of"
		echo "each Go module cache, of the modules they used, which alone are kept, of the"
		echo "MB restored and grown:"
		echo
		echo "| Cache | Kept | Of |"
		echo "| :--- | ---: | ---: |"
		while IFS="$(printf '\t')" read -r s kept all; do
			echo "| \`$s\` | $kept | $all |"
		done <"$trimmed"
		echo
	fi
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

restore() {
	local repository=${1:?names the OCI repository} out=${2:?names the output directory}
	local skip=${3:?gives the namespaces to skip, as a JSON array}
	local savers=${4:?names the jobs whose own caches to restore, as a JSON array}
	local own=${5:-false}
	local skipped=() tags started
	started=$(date +%s)
	while IFS= read -r namespace; do
		skipped+=("$(slug "$namespace")")
	done < <(jq -r '.[]' <<<"$skip")
	if ! tags=$(skopeo list-tags --no-creds --retry-times 3 "docker://$repository"); then
		echo "::warning::the caches of $repository cannot be listed, so the job starts cold" >&2
		return 0
	fi
	mkdir -p "$out"
	jq -r --argjson savers "$savers" --arg reconcile "$reconcile" --arg only "$own" --args '
		($ARGS.positional) as $skip
		# The savers of each slug, from tags of <saver>--<slug>.
		| reduce (.Tags[] | split("--") | select(length == 2)) as $t ({}; .[$t[1]][$t[0]] = true)
		| with_entries(select(.key | sub("\\.go-build$"; "") as $s | $skip | index($s) | not))
		# Of a Go build cache, the working sets of savers, when they kept one,
		# in place of the one the reconcile kept.
		| ([$savers[] | select(. != $reconcile)]) as $own
		| with_entries(if (.key | endswith(".go-build")) and (.value | keys | any(. as $by | $own | index($by)))
			then .value |= with_entries(select(.key != $reconcile)) else . end)
		| def job: sub("\\.shard-[0-9]+$"; "");
		  if $only != "false" and (any(.[] | keys[] | job; . as $by | $own | map(job) | index($by)) | not) then {} else . end
		| to_entries[] | .key as $slug | .value | keys[]
		| select(. as $by | ($by == $reconcile and $only != "alone") or ($own | index($by))) | "\(.) \($slug)"' \
		"${skipped[@]}" <<<"$tags" |
		xargs -r -P 8 -L 1 bash "$0" download "$repository" "$out"
	echo "Downloaded $(mb "$out") MB of caches in $(($(date +%s) - started))s"
}

# download downloads the cache of one saver and slug, which a copy to a
# directory names by its digest.
download() {
	local repository=$1 out=$2 saver=$3 slug=$4 image layer
	image=$(mktemp -d -p "$out")
	if skopeo copy -q --src-no-creds --retry-times 3 "docker://$repository:$saver--$slug" "dir:$image" &&
		layer=$(jq -er '.layers | select(length == 1) | .[0].digest | ltrimstr("sha256:")' "$image/manifest.json"); then
		mkdir -p "$out/$saver"
		mv "$image/$layer" "$out/$saver/$slug.tar.zst"
	else
		echo "::warning::$saver's cache of $slug cannot be downloaded, so it starts cold" >&2
	fi
	rm -rf "$image"
}

publish() {
	local dir=${1:?names the directory of the artifacts} repository=${2:?names the OCI repository}
	local here bin version
	here=$(cd "$(dirname "$0")" && pwd)
	bin=$(mktemp -d)
	trap 'rm -rf "$bin"' RETURN
	version=$(cd "$here/../modules/google/go-containerregistry" &&
		go list -m -f '{{.Version}}' github.com/google/go-containerregistry)
	GOBIN=$bin bash "$here/retry.sh" go install "github.com/google/go-containerregistry/cmd/crane@$version"
	if [ -n "${GH_TOKEN:-}" ]; then
		"$bin/crane" auth login "${repository%%/*}" --username "${GITHUB_ACTOR:?names who the token is of}" \
			--password-stdin <<<"$GH_TOKEN" >&2
	fi
	echo "**Cache volumes pushed to \`$repository\`:**"
	echo
	echo "| Tag | MB | Seconds |"
	echo "| :--- | ---: | ---: |"
	if compgen -G "$dir/cache-volumes-*/*.tar.zst" >/dev/null; then
		printf '%s\0' "$dir"/cache-volumes-*/*.tar.zst |
			xargs -0 -P 4 -n 1 bash "$0" push "$bin/crane" "$repository"
	else
		echo "| none changed | | |"
	fi
}

# push pushes one cache with crane, and prints its row of publish's table. The
# others go on when it fails, and publish fails at the end.
push() {
	local crane=$1 repository=$2 file=$3 saver slug started
	saver=$(basename "$(dirname "$file")")
	saver=${saver#cache-volumes-}
	slug=$(basename "$file" .tar.zst)
	started=$(date +%s)
	bash "$(dirname "$0")/retry.sh" "$crane" append --oci-empty-base \
		--new_layer "$file" --new_tag "$repository:$saver--$slug" >/dev/null
	echo "| \`$saver--$slug\` | $(mb "$file") | $(($(date +%s) - started)) |"
}

clean() {
	local repository=${1:?names the ghcr.io repository}
	local owner name versions listed replaced id deleted=0 failed=0
	local refused=()
	repository=${repository#ghcr.io/}
	owner=${repository%%/*}
	name=$(jq -rn --arg name "${repository#*/}" '$name | @uri')
	versions=users/$owner/packages/container/$name/versions
	listed=$(gh api --paginate "$versions?per_page=100")
	# Only an image GitHub says has no tag: one it gives no tags for stays.
	replaced=$(jq -r '.[]
		| select(.metadata.container.tags == [] and (.created_at | fromdate) < now - 24 * 60 * 60)
		| .id' <<<"$listed")
	for id in $replaced; do
		if gh api --method DELETE "$versions/$id" >/dev/null; then
			deleted=$((deleted + 1))
		else
			refused+=("$id")
		fi
	done
	# One that is gone was refused too, as when another run deleted it first. GitHub's
	# answer to that and to a token that may not delete can be the same, so what is
	# still listed says which failed.
	if [ "${#refused[@]}" -gt 0 ]; then
		listed=$(gh api --paginate "$versions?per_page=100")
		failed=$(jq -rs '[.[][].id | tostring] | map(select(IN($ARGS.positional[]))) | unique | length' \
			--args "${refused[@]}" <<<"$listed")
	fi
	echo "**Replaced cache volumes:** deleted $deleted, and $failed could not be deleted."
	echo
	[ "$failed" -eq 0 ]
}

case ${1:-} in
save)
	shift
	save "$@"
	;;
sizes)
	shift
	sizes "$@"
	;;
restore)
	shift
	restore "$@"
	;;
download)
	shift
	download "$@"
	;;
publish)
	shift
	publish "$@"
	;;
push)
	shift
	push "$@"
	;;
clean)
	shift
	clean "$@"
	;;
*)
	echo "usage: $0 save <dir> <out> <own> [<restored> <grown> [<keep>]] | sizes <dir> | restore <repository> <out> <skip> <savers> [<own>] | publish <dir> <repository> | clean <repository>" >&2; exit 2
	;;
esac
