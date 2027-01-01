<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 23. Every path has one storage class

## Context

Files live for very different lengths of time. A session's scratch is gone when
the session ends. A cache can be deleted and rebuilt. Operational state, such as
a run's notes, is kept for a while and then dropped. A record is kept for good.
A secret belongs outside the repository altogether. Nothing in a path says which
of these it is.

A durable record that cites a scratch or cache path reads as evidence and points
at nothing a week later. A secret written into the repository's directories is
one `git add` away from being published.

## Decision

Each path declares exactly one storage class, and a check holds the classes to
each other (not yet: #249).

- **The classes.**
  - _session-ephemeral_: a session's scratch, gone at its end;
  - _rebuildable cache_: deletable at any time, rebuilt on the next run;
  - _operational state_: kept for a declared retention period, then dropped;
  - _durable record_: kept for good, in the repository or a pinned artifact;
  - _secret_: kept outside every repository directory.
- **What the check refuses.**
  - a durable record that cites a session-ephemeral or cache path;
  - a secret-class path inside the repository;
  - operational state with no retention period;
  - a path with no class.
- **A record cites what will outlive it.** Evidence a record rests on is moved
  to a durable path, or cited by an evidence reference stamped with the commit
  it was taken at (the decision
  [a reference is stamped by what it cites](0019-a-reference-is-stamped-by-what-it-cites.md)),
  before the record cites it.

## Alternatives

- **Conventions by directory name**, such as `tmp/` and `cache/`. Its best case
  is no declaration. Nothing checks a convention, so a record citing `tmp/`
  reads as fine until the file is gone.
- **Everything durable.** Its best case is that nothing a record cites ever
  disappears. The repository fills with caches and scratch, and secrets get
  committed.
- **Two classes, committed or not.** Its best case is one bit to declare. It
  can't tell a cache from operational state, so nothing knows when state may be
  dropped.

## Costs

- **A class per path.** A new directory needs a declaration before the check
  passes.
- **Moving evidence.** A measurement taken in scratch has to be moved or stamped
  before a record cites it.

## Evidence

- `.gitignore`: the paths excluded from the repository, without saying why each
  is.
- [git notes](https://git-scm.com/docs/git-notes): operational state attached to
  commits, which CI keeps as a cache (not yet: #177), as the decision
  [CI logic is Go behind a forge port](0021-ci-logic-is-go-behind-a-forge-port.md)
  says.

## Revisit when

- A path needs two lifetimes at once, which one class can't express.
