#!/bin/bash
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Runs a dagger command, and prints to standard error, as it comes, what the
# functions and containers of its session print: each line as "[log] | text",
# the form in which plain progress ends its own. With plain progress the Dagger
# CLI keeps every step of the session in memory, and on a long one it falls
# minutes behind and ends before it has printed the last of them. So the command
# is run with --silent, and its log comes from the file that the collector of
# .github/actions/dagger writes with logs set, which DAGGER_LOGS names.
# It fails when the command does, and when no line came of one that passed, since
# whoever reads the log would take that for a session that printed nothing.
set -uo pipefail
: "${DAGGER_LOGS:?names the file the collector writes the logs to}"
start=$(stat -c %s "$DAGGER_LOGS") || exit 1
printed=$(mktemp)
trap 'rm -f "$printed"' EXIT
# A stream comes in pieces that end anywhere, so each waits for the rest of its
# last line, or for its end.
# shellcheck disable=SC2016 # the variables are jq's
lines='foreach (inputs | .resourceLogs[].scopeLogs[].logRecords[]) as $record ({};
	([$record.attributes[]? | {(.key): .value}] | add // {}) as $is
	| "\($record.spanId) \($is["stdio.stream"].intValue)" as $stream
	| (((.rest[$stream] // "") + ($record.body.stringValue // "")) | split("\n")) as $text
	| if $is["stdio.eof"] then .whole = $text | del(.rest[$stream])
	  else .whole = $text[:-1] | .rest[$stream] = $text[-1] end;
	.whole[] | select(. != "") | "[log] | " + .)'
# tail ends once this has.
sleep infinity &
running=$!
tail -c "+$((start + 1))" -s 1 --pid="$running" -f "$DAGGER_LOGS" |
	jq -n --unbuffered -r "$lines" | tee "$printed" >&2 &
reader=$!
"$@"
rc=$?
# The CLI has sent its last request, and the collector writes what it holds each
# second.
sleep 5
kill "$running"
wait "$reader" || { echo "::error::the log of $1 could not be read" >&2; exit 1; }
if [ "$rc" -eq 0 ] && [ ! -s "$printed" ]; then
	echo "::error::$1 passed, but nothing it printed reached $DAGGER_LOGS" >&2
	exit 1
fi
exit "$rc"
