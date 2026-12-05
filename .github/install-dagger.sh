#!/bin/sh
# Installs the Dagger CLI of release $1 for platform $2, such as linux/amd64,
# into directory $3, from Dagger's release archive, checked against $4, the
# SHA-256 of that archive pinned in the workspace. The dev container's
# install.sh and the dagger action both install it this way.
set -eu

version=$1
platform=$2
dest=$3
sha256=$4

archive=dagger_${version}_$(echo "$platform" | tr / _).tar.gz
dir=$(mktemp -d)
trap 'rm -r "$dir"' EXIT
curl -fsSLo "$dir/$archive" "https://dl.dagger.io/dagger/releases/${version#v}/$archive"
echo "$sha256  $dir/$archive" | sha256sum -c -
mkdir -p "$dest"
tar -xzf "$dir/$archive" -C "$dest" dagger
