#!/bin/sh
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Runs each case of private-module-requests, in the order /cases has them, and leaves
# below /ended when each began, how it exited and what it printed. A case is a file with
# the arguments of the Dagger CLI, one a line. It leaves what the proxy recorded of them
# in /ended/flows, from the file FLOWS names.
set -eu

# The Dagger CLI takes for a workspace what a Git repository holds.
for workspace in /khres /listed /unlisted; do
	git init --quiet "$workspace"
done

for case in /cases/*; do
	ended=/ended/${case##*/}
	mkdir -p "$ended"

	set --
	while IFS= read -r argument; do
		set -- "$@" "$argument"
	done <"$case"

	date -u +%s%3N >"$ended/began"

	status=0
	timeout 30m dagger --progress=plain "$@" >"$ended/output" 2>&1 </dev/null || status=$?
	echo "$status" >"$ended/status"
done

mv "$FLOWS" /ended/flows
