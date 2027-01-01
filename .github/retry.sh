#!/bin/bash
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Runs a command, and runs it again, up to twice, after a failure whose errors
# name the network: a registry's 429, a 502, 503 or 504, a closed or reset
# connection or HTTP/2 stream, a timeout dialling, in a handshake or awaiting a
# response, or a git remote the engine could not reach while loading a module,
# or that refused it with a 403, as GitHub at times does a public repository's
# fetch, or a package its repository refused apk, which apk calls "Permission
# denied": each is pinned to one that repository serves to anyone.
# A status counts only where the text says it is one, as "status code 429",
# "HTTP 502" or "503 Service Unavailable" does, since a bare number is as well a
# line of Dagger's plain progress, a duration or part of a commit.
# GitHub's runners share their addresses, so proxy.golang.org, sum.golang.org
# and the registries limit and drop them more than they do a laptop. A retry
# runs on the engine the failed attempt warmed, so what passed comes from its
# cache and only what failed runs again. Every other failure fails at once, and
# so does one in which a Go test ran and failed: a test of a client or a server
# prints the same errors itself, and one that fails at times must not pass by
# running again.
# Standard error passes through as it comes, and is what the patterns read;
# standard output, which a step may read, is the last attempt's alone, once it
# ends.
set -uo pipefail
status='429|502|503|504'
transient="(status|code|error|HTTP(/[0-9.]+)?)[:=]? ?E?($status)([^0-9]|\$)"
transient+="|(^|[^0-9])($status) (Too Many|Bad Gateway|Service (Temporarily )?Unavailable|Gateway Time)"
transient+='|Too Many Requests|toomanyrequests|stream error|connection reset|connection refused|unexpected EOF|: EOF$|invalid response status 403|i/o timeout|TLS handshake timeout|Client.Timeout exceeded|no such host|cannot connect to git repository|ERROR: [^ ]+-r[0-9]+: Permission denied'
# Go starts the line of a failed test with the first, indented for one in
# another. A test binary that ends with no test to blame, as on a panic in a
# goroutine or at its time limit, gives the second, with the seconds it ran,
# which one that never started has none of. go-validate names such a run as the
# third does.
failed='(^|[[:space:]])--- FAIL: |(^|[[:space:]])FAIL[[:space:]]+[^[:space:]]+[[:space:]]+[0-9.]+s([[:space:]]|$)|: package-failure: '
log=$(mktemp)
out=$(mktemp)
trap 'rm -f "$log" "$out"' EXIT
for attempt in 1 2 3; do
	# A pipeline ends once tee has written all of the log; bash may not wait for
	# a process substitution.
	"$@" 2>&1 >"$out" | tee "$log" >&2
	rc=${PIPESTATUS[0]}
	if [ "$rc" -eq 0 ] || [ "$attempt" -eq 3 ] ||
		! grep -Eq "$transient" "$log" || grep -Eq -e "$failed" "$log"; then
		cat "$out"
		exit "$rc"
	fi
	delay=$((attempt * 30))
	echo "::warning::$1 failed on the network, attempt $attempt of 3; again in ${delay}s" >&2
	sleep "$delay"
done
