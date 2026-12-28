#!/bin/sh
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Installs the Dagger CLI pinned by $1, a release and the SHA-256 of its archive
# as v1.0.0@sha256:<hex>, for platform $2, such as linux/amd64, into directory
# $3, from that archive, which must have that SHA-256. The dev container's
# install.sh and the dagger action both install it this way.
set -eu

pin=$1
platform=$2
dest=$3

version=${pin%%@*}
sha256=${pin#*@sha256:}
if [ "$pin" != "$version@sha256:$sha256" ]; then
	echo "$pin is not a release and its archive's SHA-256: want v1.0.0@sha256:<hex>" >&2
	exit 1
fi

archive=dagger_${version}_$(echo "$platform" | tr / _).tar.gz
dir=$(mktemp -d)
trap 'rm -r "$dir"' EXIT
curl -fsSLo "$dir/$archive" "https://dl.dagger.io/dagger/releases/${version#v}/$archive"
echo "$sha256  $dir/$archive" | sha256sum -c -
mkdir -p "$dest"
tar -xzf "$dir/$archive" -C "$dest" dagger
