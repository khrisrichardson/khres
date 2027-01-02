<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# conventional-commits/conventionalcommits.org

<!-- BEGIN modules -->

| Module                             | Path                           | What it is                                                                                                                                                 |
| :--------------------------------- | :----------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `conventionalcommits-org-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the repository's commits with the grammar releases read them by, and that a release announces each break of a Dagger interface |
| `release`                          | [`cmd/release`](cmd/release)   | A Dagger module that plans the repository's next release from its history: whether one is due, its version and its notes                                   |

<!-- END modules -->

[`pkg/release`](pkg/release) holds the commit grammar: a
[Conventional Commits](https://www.conventionalcommits.org) header, and git
trailers of the keys it knows. From the commits since the last release it
decides whether another is due, its semantic version, and its notes. It reads no
repository: its caller gives it the commits.

Given `--repository`, `release plan` ends the notes with how to pin the release:
the commit, the form for a Dagger module and for a Go module, and each module of
the previous release that is no longer in its directory, with its new one where
a Dagger module of the same name has one.

`conventionalcommits-org-validate/commits` holds HEAD to that grammar. Its
header must parse as a release reads it, without the `(#N)` suffix a squash
merge appends. Its trailers are read with `git interpret-trailers --parse`, as
git reads them, and each must have a known key: `Signed-off-by` and
`Co-Authored-By` naming a person as `Name <address>`, a closing keyword such as
`Closes`, or `Refs`, naming an issue as GitHub writes one, such as `#276`, or
`owner/name#276` for another repository's. A line shaped like one of those
trailers outside the last paragraph, where git does not read it, fails. A commit
that changes a decision record's decision says why in its body, and names the
issue that decided it in one of those trailers, such as `Refs: #276`. A record
is any Markdown file, whatever its name or place, whose sections are those of an
established template: adr-tools' Context and Decision, of Michael Nygard's form,
whose decision is its Decision section; or MADR's Considered Options and
Decision Outcome, whose decision is its Decision Outcome section. The types a
header may have, and the style rules, are
[commitlint](../../conventional-changelog/commitlint)'s.

A pull request lands as one squashed commit, which keeps the title and message
of its commit when it holds one, and the pull request's own title when it holds
more. The check reads a pull request at the merge GitHub makes of it, and fails
one whose merge brings more than one commit, so the message that lands is the
one it read; a push to `main`, with no merge, has nothing to count.

The `release` module, [`cmd/release`](cmd/release), gives it the repository's
history through Dagger's Git API, and `release.yaml` cuts the release it plans
each week, as the decision
[releases are cut weekly, from the commits](../../../docs/decisions/0012-releases-are-cut-weekly-from-the-commits.md)
says.

A plan reads fewer than 10,000 commits since the last release, and fails when
there are more, so that none is missing from the notes. A workspace that needs
another limit sets it in its `dagger.toml`:

```toml
[modules.release.settings]
maxCommits = 20000
```

Before it plans one, `release checked` waits for the commit's own checks, the
run of a GitHub Actions workflow, and stops the release unless they pass.

```bash
dagger call release plan # the release HEAD makes, if one is due
dagger call release plan --repository=github.com/khrisrichardson/khres notes
cd modules/conventional-commits/conventionalcommits.org/pkg && go test ./...
```

## Library

<!-- BEGIN library -->

| Package                        | What it does                                                                                                                                                                                                                                                              | Plain Go |
| :----------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | :------- |
| [`pkg/breaking`](pkg/breaking) | Judges whether a commit that breaks what a consumer uses says so: it finds the commits such a check compares, the newest release's, HEAD and HEAD's first parent, and reports each break HEAD makes while its message is not marked breaking, as package release reads it | no       |
| [`pkg/release`](pkg/release)   | Holds the commit grammar: a Conventional Commits header, and trailers of the keys it knows, which conventionalcommits-org-validate holds every commit of this repository to                                                                                               | yes      |

<details><summary>go get modules/conventional-commits/conventionalcommits.org/pkg/breaking</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/conventional-commits/conventionalcommits.org/pkg/breaking@$COMMIT" \
	"$at/conventional-commits/conventionalcommits.org/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/outcome@$COMMIT"
```

</details>

<details><summary>go get modules/conventional-commits/conventionalcommits.org/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/conventional-commits/conventionalcommits.org/pkg@$COMMIT"
```

</details>

<details><summary>pkg/breaking</summary>

Package breaking judges whether a commit that breaks what a consumer uses says
so: it finds the commits such a check compares, the newest release's, HEAD and
HEAD's first parent, and reports each break HEAD makes while its message is not
marked breaking, as package release reads it. What a break is, and how one is
found, is its caller's: a Dagger interface's, a Go API's.

</details>

<details><summary>pkg/release</summary>

Package release holds the commit grammar: a Conventional Commits header, and
trailers of the keys it knows, which conventionalcommits-org-validate holds
every commit of this repository to. It decides from the commits since the last
release whether another is due, its semantic version, and its notes. It reads no
repository: its caller gives it the commits.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                             | What it does                                                         |
| :-------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------- |
| [`dagger call conventionalcommits-org-validate --help`](cmd/validate)                               | lists the functions of `conventionalcommits-org-validate`            |
| [`dagger call release --help`](cmd/release)                                                         | lists the functions of `release`                                     |
| [`dagger check conventionalcommits-org-validate/commits`](cmd/validate/main.go#L113)                | fails when HEAD's message breaks the grammar releases read it by     |
| [`dagger check conventionalcommits-org-validate/dagger-interfaces`](cmd/validate/interfaces.go#L72) | fails when HEAD breaks a Dagger interface unmarked                   |
| [`dagger check conventionalcommits-org-validate/planted`](cmd/validate/planted.go#L49)              | fails when a check of this module misses a planted problem           |
| `dagger generate --generator=conventionalcommits-org-validate/wolfi-lock -y`                        | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins, |

| Package             | Pinned by               | Verified by                                    | Value       |
| :------------------ | :---------------------- | :--------------------------------------------- | :---------- |
| `pkg:apk/wolfi/git` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `2.98.0-r1` |

<!-- END running -->
