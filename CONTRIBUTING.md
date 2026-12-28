<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Contributing

Bug reports, questions and changes are welcome. A vulnerability is the
exception: report it privately, as [SECURITY.md](SECURITY.md) says, not in an
issue or a pull request.

## Reporting a bug

Open an [issue](https://github.com/khrisrichardson/khres/issues). Say what you
ran, such as a check or generator by the name `dagger check -l` or
`dagger generate -l` gives it, the commit and the Dagger CLI release you ran it
with, what you expected, and what happened, with its output. Issues are public,
and closed ones stay searchable.

## Proposing a change

Open an issue first for a new feature, a new tool module, or a change to one of
the [decisions](docs/decisions), so the design is agreed before the code is
written. A bug fix or a documentation change can go straight to a pull request.

## What a change needs

- **Tests.** New or changed behavior comes with tests in the same pull request:
  Go tests beside the code they test, in `*_test.go` files, which
  `go-validate/modules/test` runs, with the race detector, for every Go module
  the change affects. A change to a generator's output is covered by its stale
  check, which fails when the committed files differ from what the generator
  writes.
- **A passing `dagger check`.** CI runs every check the change affects on each
  pull request, as the decision
  [a change runs what it affects](docs/decisions/0009-a-change-runs-what-it-affects.md)
  describes; run them locally first, as
  [Getting started](README.md#getting-started) shows. Among them are
  golangci-lint, govulncheck, Grype, the secret scan and the stale checks of the
  generators; CodeQL also analyzes each pull request.
- **A license on every file.** A new file starts with its copyright and SPDX
  license identifier in a comment, as the files beside it do.
  `reuse-validate/licenses` fails when a file has neither a header nor an entry
  in [REUSE.toml](REUSE.toml), which is for files that take no comment, that a
  tool writes, or that come from another project.
- **Generated files left to their generators.** A file a generator writes says
  so at its top, and names the template or source to edit instead. Edit that,
  then run the generator, as `dagger generate --generator=<name> -y`.
- **Decisions kept current.** A change that alters a decision rewrites its
  record in [docs/decisions](docs/decisions), so every record describes the
  workspace as it is. A commit that changes a record's Decision section says why
  in its body and names the issue that decided it in a trailer, such as
  `Refs: #276`.
- **Commits that pass `commitlint-validate/commits`,** which checks them against
  [.commitlintrc.yaml](.commitlintrc.yaml): commitlint's
  [conventional configuration](https://www.npmjs.com/package/@commitlint/config-conventional),
  with a header in lower case, a body, no line over 100 characters, and a
  [DCO](https://developercertificate.org) sign-off, which `git commit -s` adds.
  Write the header in the imperative mood and the message in US spelling, which
  no check reads. `main` accepts only signed commits, and a pull request holds
  one commit, which lands as one squashed commit with its title and message.
- **Commits that pass `conventionalcommits-org-validate/commits`,** which reads
  them with the grammar releases read them by: a header a release can count, and
  trailers, all in the message's last paragraph, of the keys it knows:
  `Signed-off-by` and `Co-Authored-By` as `Name <address>`, and `Refs` or a
  closing keyword such as `Closes`, each naming an issue as `#276`, or as
  `owner/name#276` for another repository's. The colon after the key is what
  makes git read the line, so write `Closes: #276`, not `Closes #276`.
