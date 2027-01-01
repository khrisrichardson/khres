<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 19. A reference is stamped by what it cites

## Context

Code, comments and documents cite decisions, rules, issues and other code. When
a citation is free text, nothing reads it. A reference to a section that moved,
a rule that changed or a function that was renamed goes on saying what is no
longer true, and no check notices.

A citation that tooling can check needs three things: a grammar a machine can
parse, an anchor that stays put when the text around it changes, and a stamp
that changes when, and only when, the cited thing does.

## Decision

Every cross-reference is written in one grammar, and tooling stamps it.

- **One grammar.** `kind ":" [repository] ["//" path] ["#" anchor] ["@" stamp]`,
  with a closed set of kinds: `code`, `decision` and `rule`. The `reference`
  package states it, parses it and writes it back in one canonical spelling.
- **An issue is cited as its tracker writes it**, such as `#250` or
  `owner/name#12`, which its forge links and closes. It has no content of the
  repository's to stamp, so this grammar has no kind for it.
- **The repository may be left out** to mean the repository the reference is
  written in, so a reference within one repository survives the repository
  moving. Two slashes end the repository and start the path, since a
  repository's own path may have any number of segments.
- **Anchors are stable names.** A Go identifier, a heading's explicit id, or a
  rule's key. Never a line number or a section number, each of which moves when
  the text around it does.
- **Two kinds of stamp.**
  - A live reference ("this implements X") carries the digest of the node it
    cites: a Go declaration as gofmt prints it, a Markdown section from its
    heading to the next of the same level, a rule as its configuration node. A
    change to that node makes the reference stale. Formatting alone moves no
    digest.
  - An evidence reference ("measured at Y") carries the time and commit it was
    made at, as a Go pseudo-version's suffix does, and is frozen.
- **Tooling writes every stamp.** A command writes it, a check verifies it, and
  acknowledging a stale reference re-stamps it. A stamp no command wrote is
  refused (not yet: #250).
- **The check runs both ways** (not yet: #250). A reference to a target that
  doesn't exist fails, a changed target flags each live reference to it, and a
  target that loses its last reference is reported.

## Alternatives

- **Free-text citations**, as most repositories write them. Their best case is
  no tooling. Nothing can tell a stale citation from a current one.
- **A commit hash as the stamp.** Its best case is a stamp every tool already
  understands. A rebase or squash merge rewrites the hashes of commits made
  before landing, a commit can't cite itself, and a hash of the whole repository
  moves on every unrelated change. Commit hashes stay for evidence.
- **Line or section anchors**, as forge permalinks use. Their best case is
  precision on the day they are written. They point at the wrong text after the
  next edit above them.
- **A single slash between repository and path**, as `<repo>/<path>`. Its best
  case is a shorter spelling. A parser can't tell where a repository with nested
  groups ends and its path begins.
- **URLs.** Their best case is that a browser opens them. They tie every
  reference to one forge's layout, and carry no stamp.

## Costs

- **A digester per kind.** Each kind defines what its node is, so code, sections
  and rules each need their own.
- **References are longer than prose.** A reader sees `decision://...#...` where
  a sentence would have named the decision in a few words.
- **Acknowledging staleness is a step.** A changed target flags its references
  until someone re-stamps them.

## Evidence

- `modules/khrisrichardson/khres/pkg/reference`: the grammar, its parser and its
  canonical writer.
- [go-getter subdirectories](https://github.com/hashicorp/go-getter#subdirectories):
  `//` marks a path inside a repository, as Terraform and kustomize also write
  it.
- [Go doc links](https://go.dev/doc/comment#doclinks): a stable identifier as an
  anchor, without a stamp.
- [The Linux kernel's `Fixes:` tag](https://docs.kernel.org/process/submitting-patches.html#describe-your-changes):
  a commit hash plus subject, which names its target but can't tell when the
  target has changed.

## Revisit when

- A forge offers stable, content-addressed links to code and sections, which
  could replace the digesters.
