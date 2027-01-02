#!/bin/sh
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Follows the steps in /steps in the repository at /repository, in order, until one fails,
# and then runs the controls in /guards. A step is a directory with the text of a block, and
# with the name of its file unless it is a command. It leaves below /ended how each ended,
# and the repository as the steps left it.
set -eu

# The Dagger CLI takes the workspace of the session it is in for its own, unless it is told.
mkdir /named
cat >/named/dagger <<'END'
#!/bin/sh
# Only the plain progress shows what a function prints, and install takes no such flag.
[ "$1" = install ] || set -- --progress=plain "$@"
exec /usr/local/bin/dagger -W /repository "$@"
END
chmod +x /named/dagger
PATH=/named:$PATH
export PATH

cd /repository
git init --quiet --initial-branch=main
git add --all
git commit --quiet --message='chore: start'

# The first command of a block that fails ends it: whoever follows it would stop there.
run() {
	mkdir -p "$2"
	status=0
	timeout 30m bash -e "$1" >"$2/output" 2>&1 </dev/null || status=$?
	echo "$status" >"$2/status"
}

for step in /steps/*; do
	ended=/ended/${step##*/}

	if [ -e "$step/file" ]; then
		mkdir -p "$ended"
		cp "$step/text" "$(cat "$step/file")"
		: >"$ended/output"
		echo 0 >"$ended/status"
	else
		run "$step/text" "$ended"
		[ "$(cat "$ended/status")" = 0 ] || exit 0
	fi

	git add --all
	git diff --cached --quiet || git commit --quiet --message='chore: step'
done

cp -R /repository /ended/repository
rm -rf /ended/repository/.git

for guard in /guards/*; do
	run "$guard" "/ended/${guard##*/}"
	git checkout --quiet -- .
done
