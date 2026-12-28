<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 24. Apache-2.0, with a DCO sign-off on every commit

## Context

The library is imported into other repositories' builds, and its KRM function
images run under other repositories' kustomize. A consumer needs to know, for
every file, what license it carries and who may contribute it. A patent clause
matters to companies that adopt it, and a contributor's certification matters to
anyone who later relicenses or audits the code.

## Decision

- **Apache-2.0.** The repository is licensed under Apache-2.0, for its explicit
  patent grant and its acceptance by companies that adopt open source.
- **Every file says so.** Each hand-written file carries an SPDX license
  identifier and its copyright. goheader holds Go files to it, and REUSE holds
  every other file (#171).
- **Ported code keeps its license.** A file ported from another project stays
  under that project's license, with its notice, and its SPDX identifier says
  which. The exception is listed in `.golangci.yml` with its reason.
- **A DCO sign-off on every commit.** Each commit carries a `Signed-off-by:`
  trailer certifying the Developer Certificate of Origin, and commitlint refuses
  a commit without one. There is no contributor license agreement.
- **Dependencies from an allowlist.** Every dependency's license is on a list
  kept in the repository, with a reason per entry (#171).

## Alternatives

- **MIT.** Its best case is the shortest license and the widest reuse. It grants
  no patent rights, which some adopters' legal review requires.
- **MPL-2.0**, as Talos uses. Its best case is that changes to the library's own
  files stay open. File-level copyleft asks each consumer that modifies a file
  to publish it, a cost a library imported into private builds shouldn't impose.
- **A contributor license agreement.** Its best case is the right to relicense.
  It asks each contributor to sign a document before their first change, which
  deters contributions, and the DCO certifies origin without it.

## Costs

- **A sign-off line on every commit**, and a refused commit for a contributor
  who forgets it.
- **A header in every file**, including small ones.
- **An allowlist to keep** as dependencies change.

## Evidence

- `LICENSE`: the Apache License 2.0.
- `.commitlintrc.yaml`: its `signed-off-by` rule.
- `.golangci.yml`, goheader: the copyright and SPDX template, and the exception
  for the files ported under MPL-2.0.
- `go-licenses-validate/modules/licenses`: the license of every Go dependency.
  Its allowlist, with a reason per entry, is in `dagger.toml`.
- [Developer Certificate of Origin](https://developercertificate.org).
- [REUSE](https://reuse.software): a license and copyright for every file.

## Revisit when

- A consumer's legal review requires a CLA, or a license Apache-2.0 doesn't
  satisfy.
