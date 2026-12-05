#!/bin/sh
# Keep every Go module current: the newest version of each module it requires
# directly, go fix, and a go directive matching this toolchain's version. The
# Dagger SDK builds each Dagger module (module paths starting "dagger") with the
# Go its go directive names, so they take the same version, and one it cannot
# run fails its codegen.
#
# Only direct requirements move, each to @upgrade: its newest release, or the
# version required now when that is newer. dagger.io/dagger is the exception: it
# moves to the release dagger.toml's targetVersion names, the one the Go SDK
# generates the modules for. @upgrade would never move it: its releases are
# prereleases, newer than any release, so the version required now wins. The
# indirect ones follow what the modules requiring them declare, which is how
# k8s.io/apimachinery keeps the k8s.io/kube-openapi it was released with rather
# than one built for the next release, which it does not compile against. A
# module replaced with a directory has no versions to move to.
#
# A module that replaces another with a directory, as the Dagger modules do
# their libraries, needs the requirements of the module it replaces with. Each
# module is upgraded on its own, so one upgraded earlier in this run can leave a
# module that replaces with it needing go.mod and go.sum changes before go get
# and go fix can load its packages; and one upgraded later leaves it stale. So
# each module is tidied before it is upgraded, and every module again once all
# are upgraded.
set -eu

host=$(go env GOVERSION)
host=${host#go}

# sdk is the Dagger release the modules are generated for, dagger.toml's
# targetVersion, which transform/update reads.
sdk=${DAGGER_SDK_VERSION:?transform/update sets DAGGER_SDK_VERSION}

# each runs a command in the module of each go.mod, as Dagger builds it.
each() {
	find . -name go.mod | sort | while read -r gomod; do
		dir=$(dirname "$gomod")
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

upgrade() {
	echo "== $1 (go $host)"
	go mod tidy
	direct=$(go list -mod=mod -m -f '{{if not (or .Main .Indirect .Replace)}}{{.Path}}@upgrade{{end}}' all |
		sed "s|^dagger.io/dagger@upgrade\$|dagger.io/dagger@$sdk|")
	if [ -n "$direct" ]; then
		# One argument per module.
		# shellcheck disable=SC2086
		go get $direct
	fi
	go fix ./...
	go mod edit -go="$host"
}

tidy() {
	go mod tidy -compat="$host"
}

each upgrade
each tidy
