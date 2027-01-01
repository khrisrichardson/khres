<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 18. A decision is a check, a doc or a record

## Context

A decision that lives only in someone's head, or in a closed pull request, is
remade differently the next time, and nothing notices. Writing it down doesn't
make it hold: a record that nothing checks drifts from the code, and a reader
can't tell which records are still in force.

The strongest form of a decision is one that fails when it's broken. The
decision
[generated, discovered or checked, not merely conventional](0005-generated-discovered-or-checked.md)
holds the repository's files to that: generated, discovered or checked, never
merely conventional. The same order applies to the decisions themselves.

## Decision

- **Strongest form first.** A decision is held by a failing test or check where
  one can express it. Where it shapes one package, its package doc states it.
  Otherwise, and for every decision weighed against alternatives, it gets a
  record here.
- **One decision per record.** A record has the same sections every time:
  Context, Decision, Alternatives, Costs, Evidence, and Revisit when. Where a
  check holds the decision, the Decision names it.
- **Alternatives on their merits.** Each alternative states its best case and
  what it costs.
- **Every record is in force.** A record describes the design as decided. When
  later work changes a cost or a detail the decision still holds, the record is
  rewritten to match, not amended with a note.
- **A changed decision is rewritten in place, with its reason.** When a record's
  choice, scope or enforcing check changes, the record is rewritten into the new
  decision. Its commit says why in its body, and names the issue that decided it
  in a trailer, such as `Refs: #276`, so the record's log leads to the
  discussion. A check holds this on the commit that lands: a change to a
  record's Decision section fails without both (#276). A change that only
  renumbers records or rewrites references to them is recognised from its diff
  as mechanical and needs neither.
- **A decision that leaves, moves.** A record whose decision belongs to another
  repository moves there, and the records after it are renumbered with no gap. A
  reference names a record by its name, `decision:<repo>//<name>`, never by its
  number, so renumbering moves no reference (not yet: #250).
- **Revisit when.** Each record names what would reopen it, so a reader can tell
  when it no longer applies.
- **Declined proposals are listed.** A proposal weighed and declined without a
  record of its own is listed in this directory's README, with why it was
  declined and what would reopen it. An option a record weighed stays in that
  record's Alternatives.
- **The index is generated.** The list of records in the README is written from
  the records' titles, and its stale check fails when a record is added or
  retitled without it.

## Alternatives

- **Records that are never edited**, each superseded in full by a new one when
  anything changes. Its best case is a complete history in the directory. A
  reader has to follow a chain of records to learn the current design, and a
  cost removed by later work stays written in a record that is still in force.
  Git keeps the history.
- **A decision log**, one dated line per decision. Its best case is the least
  writing. It records what was decided but not what it was weighed against, so
  the same alternatives come back.
- **Records only, no checks.** Its best case is one place for every decision. A
  record nothing checks drifts from the code without anyone noticing.

## Costs

- **A record moves with the code.** A change that alters what a record says
  rewrites the record in the same change.
- **A Decision edit needs a reason and an issue.** Even a wording fix in the
  Decision section says why and names an issue, since the check can't tell
  wording from substance.
- **History is in git, not in the records.** A reader who wants to know how a
  decision changed reads the record's log.

## Evidence

- [Documenting architecture decisions](https://cognitect.com/blog/2011/11/15/documenting-architecture-decisions),
  Michael Nygard: the form these records follow, with context, decision and
  consequences.
- `docs/decisions/README.md`: the generated index and the Declined list.

## Revisit when

- A consumer needs a record's past wording to interpret something built against
  it, which git history doesn't serve.
