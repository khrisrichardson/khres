#!/bin/sh
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Keep every Go module GO_MODULES names, a directory a line, current: the newest
# version of each module it requires directly that the release-age floor admits,
# and the go directive
# `decision://a-library-names-the-oldest-go-its-dependencies-allow` calls for.
#
# A library module, one GO_LIBRARIES names, starts from GO_LIBRARY_FLOOR, the
# oldest supported Go release, and go mod tidy raises it to the highest go
# directive of its graph, the oldest its dependencies allow. Every other module
# names this toolchain's version: the Dagger SDK builds each Dagger module
# (module paths starting "dagger") with the Go its go directive names, and one
# it cannot run fails its codegen.
#
# GO_MOVES, when it is set, names a file of the versions to move to, and only the
# requirements it names move. Without it every direct requirement does.
#
# Only direct requirements move, each to @upgrade: its newest release, or the
# version required now when that is newer. A version published after
# RELEASED_BEFORE, the release-age floor's cutoff, is passed over for the newest
# older one that is newer than the version required now; with none, the
# requirement stays. RULED_BEFORE has the cutoffs of requirements that are held
# to another. dagger.io/dagger is the exception: it
# moves to the release dagger.toml's targetVersion names, the one the Go SDK
# generates the modules for. @upgrade would never move it: its releases are
# prereleases, newer than any release, so the version required now wins. With no
# targetVersion, DAGGER_SDK_VERSION is empty and it stays. So does a module that
# GO_HELD names, a path a line: the workspace holds the versions of those, and
# their hosts may not answer. The indirect ones
# follow what the modules requiring them declare, which is how
# k8s.io/apimachinery keeps the k8s.io/kube-openapi it was released with rather
# than one built for the next release, which it does not compile against. A
# module replaced with a directory has no versions to move to.
#
# A module that replaces another with a directory, as the Dagger modules do
# their libraries, needs the requirements of the module it replaces with. Each
# module is upgraded on its own, so one upgraded earlier in this run can leave a
# module that replaces with it needing go.mod and go.sum changes before go get
# can load its packages; and one upgraded later leaves it stale. So
# each module is tidied before it is upgraded, and every module again once all
# are upgraded.
set -eu

host=$(go env GOVERSION)
host=${host#go}

# sdk is the Dagger release the modules are generated for, dagger.toml's
# targetVersion, or empty when it sets none.
sdk=${DAGGER_SDK_VERSION?go-generate/update sets DAGGER_SDK_VERSION}

# modules are the Go modules' directories, one a line, in the order they are
# upgraded.
modules=${GO_MODULES:?go-generate/update sets GO_MODULES}

# libraries are the library modules' directories, one a line, none when no
# module requires another, and floor the go directive they start from.
libraries=${GO_LIBRARIES?go-generate/update sets GO_LIBRARIES}
floor=${GO_LIBRARY_FLOOR:?go-generate/update sets GO_LIBRARY_FLOOR}

# held are the paths of the modules the workspace holds itself, one a line, or
# none.
held=${GO_HELD-}

# moves is a file of the versions to move to, a module's directory and a
# requirement's path@version a line, or empty to find the newest. floored is the
# release-age floor's cutoff those are held to, an RFC 3339 time in UTC, and
# ruled the requirements held to another, a module's directory, a requirement's
# path and its cutoff a line, or none.
moves=${GO_MOVES-}
if [ -z "$moves" ]; then
	floored=${RELEASED_BEFORE:?go-generate/update sets RELEASED_BEFORE}
	ruled=${RULED_BEFORE?go-generate/update sets RULED_BEFORE}
fi

# published is what go list -m prints of a version: it and when it was
# published, in the cutoff's form.
published='{{.Version}} {{.Time.UTC.Format "2006-01-02T15:04:05Z07:00"}}'

# each runs a command in each module, as Dagger builds it.
each() {
	printf '%s\n' "$modules" | while read -r dir; do
		(
			cd "$dir"
			if grep -q '^module dagger' go.mod; then
				# Dagger builds each module on its own, outside any go.work, so
				# its dependencies are resolved the same way here.
				export GOWORK=off
			fi
			"$@" "$dir"
		)
	done
}

# library succeeds when the module in directory $1 is a library module.
library() {
	printf '%s\n' "$libraries" | grep -qxF "$1"
}

# before prints the cutoff of the requirement of path $2 in the module in
# directory $1.
before() {
	printf '%s\n' "$ruled" | awk -v dir="$1" -v p="$2" -v at="$floored" \
		'$1 == dir && $2 == p { at = $3 } END { print at }'
}

# young succeeds when a version published at $1 is newer than the cutoff.
young() {
	expr "$1" \> "$cutoff" >/dev/null
}

# asked prints the direct requirements, "path version" a line on its input, that
# are to be asked for: neither dagger.io/dagger nor a module of held, which it
# says stay.
asked() {
	while read -r path version; do
		if [ -z "$path" ] || [ "$path" = dagger.io/dagger ]; then
			continue
		elif printf '%s\n' "$held" | grep -qxF "$path"; then
			echo "$path: stays at $version, since the workspace holds its versions" >&2
		else
			echo "$path $version"
		fi
	done
}

# aged prints path@version for each direct requirement, "path version" a line
# in $2, of the module in directory $1, that has a version to move to: the newest @upgrade reaches that was
# published by the cutoff, stepping down from @upgrade until the oldest version
# newer than the one required now. It fails when go list does, as for a module
# whose host does not answer, or a failed lookup would pass for nothing to move.
# So no go list is in a pipeline, which has the status of its last command
# alone, and each says what a failure does: BusyBox drops set -e in $(aged).
aged() {
	dir=$1 required=$2
	[ -n "$required" ] || return 0
	# shellcheck disable=SC2046 # one argument per requirement
	newest=$(go list -m -f "{{.Path}} $published" \
		$(printf '%s\n' "$required" | sed 's/ .*/@upgrade/')) || return 1
	printf '%s\n' "$newest" | while read -r path target at; do
		version=$(printf '%s\n' "$required" | awk -v p="$path" '$1 == p { print $2 }')
		[ "$target" != "$version" ] || continue
		cutoff=$(before "$dir" "$path") || exit 1
		lowest=
		while young "$at"; do
			[ -n "$lowest" ] || lowest=$(go list -m -f '{{.Version}}' "$path@>$version") || exit 1
			if [ "$target" = "$lowest" ]; then
				echo "$path: every version newer than $version is younger than $cutoff" >&2
				target=
				break
			fi
			older=$(go list -m -f "$published" "$path@<$target") || exit 1
			target=${older% *} at=${older#* }
		done
		[ -z "$target" ] || echo "$path@$target"
	done
}

# directFormat is what go list -m prints of a direct requirement, one not
# replaced: its path and version.
directFormat='{{if not (or .Main .Indirect .Replace)}}{{.Path}} {{.Version}}{{end}}'

upgrade() {
	if library "$1"; then directive=$floor; else directive=$host; fi
	echo "== $1 (go $directive)"
	go mod tidy
	direct=$(go list -mod=mod -m -f "$directFormat" all)
	if [ -n "$moves" ]; then
		targets=$(awk -v dir="$1" '$1 == dir { print $2 }' "$moves")
	else
		targets=$(aged "$1" "$(printf '%s\n' "$direct" | asked)")
	fi
	if [ -n "$sdk" ] && printf '%s\n' "$direct" | grep -q '^dagger\.io/dagger '; then
		targets="$targets dagger.io/dagger@$sdk"
	fi
	if [ -n "$targets" ]; then
		# shellcheck disable=SC2086 # one argument per module
		go get $targets
	fi
	go mod edit -go="$directive"
}

tidy() {
	go mod tidy -compat="$host"
}

# gomods prints a checksum of every go.mod.
gomods() {
	find . -name go.mod | sort | xargs cat | cksum
}

# tidyLibrary tidies the module in directory $1 when it is a library module.
tidyLibrary() {
	if library "$1"; then tidy; fi
}

each upgrade
each tidy

# Tidying a library raises its go directive to its graph's highest, which a
# library it replaces with a directory may raise after it is tidied; so the
# libraries are tidied again until none moves.
while :; do
	before=$(gomods)
	each tidyLibrary
	[ "$before" != "$(gomods)" ] || break
done
