#!/bin/sh
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Installs what install.yaml pins into the dev container: its Wolfi packages,
# then the Dagger CLI, checked against the SHA-256 pinned for this platform.
set -eu

pins=$(dirname "$0")/install.yaml

# marked prints each pin of install.yaml as its purl and its value, from each
# line KEY: VALUE # pin: PURL, whatever comment follows.
marked() {
	awk '$3 == "#" && $4 == "pin:" { print $5, $2 }' "$pins"
}

# pinned prints the value install.yaml pins of the package the purl $1 names,
# whatever its key.
pinned() {
	value=$(marked | awk -v purl="$1" '$1 == purl { print $2 }')
	if [ -z "$value" ]; then
		echo "install.yaml pins no $1" >&2
		exit 1
	fi
	echo "$value"
}

# Each Wolfi package as name=version: the name from the purl, the version from
# the value.
packages=$(marked | sed -n 's|^pkg:apk/wolfi/\([^ ]*\) |\1=|p')
if [ -z "$packages" ]; then
	echo "install.yaml pins no Wolfi package" >&2
	exit 1
fi
# shellcheck disable=SC2086 # one word per package
apk add --no-cache $packages

case $(uname -m) in
x86_64) platform=linux/amd64 ;;
aarch64) platform=linux/arm64 ;;
*)
	echo "no Dagger CLI is pinned for $(uname -m)" >&2
	exit 1
	;;
esac
cli=$(pinned "pkg:github/dagger/dagger?file_name=dagger_v*_$(echo "$platform" | tr / _).tar.gz")
sh "$(dirname "$0")/install-dagger.sh" \
	"$cli" "$platform" /usr/local/bin
dagger version
