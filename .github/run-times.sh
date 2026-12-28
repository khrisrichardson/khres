#!/bin/sh
# Copyright 2026 Khris Richardson
# SPDX-License-Identifier: Apache-2.0
#
# Prints, in Markdown, where this run of the workflow spent its time, for the
# run's summary: the job that finished last, which the gate waited for, with
# its slowest steps, then every finished job, with how long it waited for a
# runner, how long it ran, and when it finished, from the run's first job. It
# needs gh with a token that can read the repository's actions,
# GITHUB_REPOSITORY, GITHUB_RUN_ID and GITHUB_RUN_ATTEMPT.
set -eu
repo=${GITHUB_REPOSITORY:?names the repository, as owner/name}
run=${GITHUB_RUN_ID:?names the run}
attempt=${GITHUB_RUN_ATTEMPT:-1}
gh api --paginate "repos/$repo/actions/runs/$run/attempts/$attempt/jobs?per_page=100" --jq '.jobs[]' |
	jq -rs '
	def secs: fromdateiso8601;
	def span: if . < 60 then "\(.)s" else "\(. / 60 | floor)m\(. % 60)s" end;
	map(select(.conclusion != null and .conclusion != "skipped" and .started_at != null and .completed_at != null))
	| if length == 0 then "No job of this run has finished." else
	(map(.created_at | secs) | min) as $start
	| map(. + {
		waited: ((.started_at | secs) - (.created_at | secs)),
		ran: ((.completed_at | secs) - (.started_at | secs)),
		finished: ((.completed_at | secs) - $start)
	})
	| sort_by(-.finished) as $jobs
	| $jobs[0] as $last
	| "**Time:** the run took \($last.finished | span) to its last job, `\($last.name)`, "
	+ "which ran \($last.ran | span) after waiting \($last.waited | span) for a runner. "
	+ "Its slowest steps:\n\n"
	+ ([$last.steps[]? | select(.started_at != null and .completed_at != null)
		| {name, took: ((.completed_at | secs) - (.started_at | secs))}]
		| sort_by(-.took) | .[:3] | map("- \(.name): \(.took | span)") | join("\n"))
	+ "\n\n<details><summary>Every job, last to finish first</summary>\n\n"
	+ "| Job | Waited | Ran | Finished |\n| :--- | ---: | ---: | ---: |\n"
	+ ($jobs | map("| `\(.name)` | \(.waited | span) | \(.ran | span) | \(.finished | span) |") | join("\n"))
	+ "\n\n</details>"
	end'
