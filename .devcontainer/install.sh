#!/bin/sh
# Installs what install.yaml pins into the dev container: its Wolfi packages,
# then the Dagger CLI, checked against the SHA-256 pinned for this platform.
set -eu

pins=$(dirname "$0")/install.yaml

# setters prints each pin of install.yaml as its setter and its value, from
# each line KEY: VALUE # kpt-set: ${SETTER}, the form the workspace library's
# Pinned reads.
setters() {
	awk 'NF == 5 && $3 == "#" && $4 == "kpt-set:" && $5 ~ /^\$\{.*\}$/ {
		print substr($5, 3, length($5) - 3), $2
	}' "$pins"
}

# pinned prints the value install.yaml pins by the setter $1, whatever its key.
pinned() {
	value=$(setters | awk -v setter="$1" '$1 == setter { print $2 }')
	if [ -z "$value" ]; then
		echo "install.yaml pins no $1" >&2
		exit 1
	fi
	echo "$value"
}

# Each Wolfi package as name=version: the name from the setter, the version
# from the value.
packages=$(setters | sed -n 's|^https://packages\.wolfi\.dev/os?name=\([^ ]*\) |\1=|p')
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
sh "$(dirname "$0")/../.github/install-dagger.sh" \
	"$(pinned dagger.toml)" "$platform" /usr/local/bin "$(pinned "dagger.toml@$platform")"
dagger version
