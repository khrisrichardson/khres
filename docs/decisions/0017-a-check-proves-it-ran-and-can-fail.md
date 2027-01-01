<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 17. A check proves it ran and that it can fail

## Context

A check that passes says one of three things: it examined its inputs and found
nothing wrong, it examined nothing, or it couldn't tell. Only the first is a
pass. A skipped step, an interrupted run, a swallowed error, a misread exit
code, an empty match, or a parser that reads nothing from its tool's output all
end the same way as a clean run, with no findings.

A check can also pass because it can't fail: a rule that matches nothing, a
parser that never recognizes its tool's format, a scanner whose database is
empty. A repository that adopts such a check has nothing else to catch it, so
every check in the admission bar has to show both that it ran and that it can
fail.

## Decision

- **Three outcomes.** A check ends clean, with findings, or could not run, and
  says which with a receipt of what it ran (#194).
  - Could not run blocks, as findings do.
  - A check whose instrument isn't compiled into the binary that runs it could
    not run. It is never skipped.
  - An error branch that returns a zero value with a nil error is refused by
    lint, since it turns a failure into a clean result.
- **Examining nothing is not clean.** A check runs only when a change affects
  what it reads (the decision
  [a change runs what it affects](0009-a-change-runs-what-it-affects.md)). If it
  then examines nothing, its inputs or its tool are wrong, and it could not run.
  A generator whose inputs matched nothing is reported the same way (#126,
  #127).
- **Two controls per findings check.** Each check that reports findings runs on
  a planted finding it must report, the positive control, and on an input it
  must not report, the negative control (#128).
- **Unknown output is never clean.** A reader whose verdict rests on a tool's
  output either fails on output it does not know, or has a control that runs the
  pinned tool. A capture of a tool's output names the release that wrote it
  (#200).
- **A release ships only if it catches its corpus.** The positive controls form
  a corpus of planted violations. A release of a check is published only if it
  reports every one. An adopter has no other protection against a check that
  silently passes.
- **Each release is judged by the previous one.** The bar's checks run on their
  own repository using the last published release, so a change that breaks a
  check can't also approve itself (not yet: #279, #521).

## Alternatives

- **Pass unless findings**, as most tools report. Its best case is the least
  code per check. Every way a check can fail to run reads as a pass.
- **Skip as a fourth outcome.** Its best case is an honest report when a check
  doesn't apply. Under the decision
  [a change runs what it affects](0009-a-change-runs-what-it-affects.md) a check
  that doesn't apply doesn't run, so a skip from a check that did run hides a
  fault.
- **Controls in CI only.** Its best case is no gate on publishing. A consumer
  takes the published check, so a check whose controls fail would still reach
  them.

## Costs

- **A receipt per check.** Each check records what it ran and how much it
  examined.
- **Two fixtures per findings check**, and a run of the tool for each reader
  that cannot tell output it does not know.
- **A broken check blocks.** A flaky tool or a missing database blocks a change
  until it is fixed, rather than letting it through.

## Evidence

- `nilnil` and `nilerr`, on through `.golangci.yml`'s `default: all`: lint
  already refuses two of the ways a failure reads as a pass.
- [SARIF 2.1.0](https://docs.oasis-open.org/sarif/sarif/v2.1.0/sarif-v2.1.0.html),
  `invocation.executionSuccessful`: the standard results format keeps "the tool
  ran" separate from "the tool found nothing".

## Revisit when

- A check has a legitimate run that examines nothing, which this record would
  block.
