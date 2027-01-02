<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# golang/exp

<!-- BEGIN modules -->

| Module         | Path                           | What it is                                                                                                    |
| :------------- | :----------------------------- | :------------------------------------------------------------------------------------------------------------ |
| `apidiff`      | [`cmd/apidiff`](cmd/apidiff)   | A Dagger module for apidiff, built from source at the commit of the branch pinned in pinned.go                |
| `exp-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks, with apidiff, that a release announces each break of a Go library's exported API |

<!-- END modules -->

`exp-validate/exported-api` holds each commit to the decision
[an incompatible change is a breaking release](../../../docs/decisions/0014-an-incompatible-change-is-a-breaking-release.md)
for the Go libraries: it fails when a commit breaks a library's exported API and
its message is not marked breaking, with `!` or a `BREAKING CHANGE:` footer. A
library is a Go module that, at the newest release, another module of the
workspace required, or that had no program and a package another repository can
import. A break is what [apidiff](https://pkg.go.dev/golang.org/x/exp/apidiff)
reports as incompatible, or a library that is gone. `internal` packages and
commands are left out, since no other module can import them. The same rule for
Dagger interfaces is
[`conventionalcommits-org-validate/dagger-interfaces`](../../conventional-commits/conventionalcommits.org).

It loads only the libraries whose files differ between a commit and its first
parent. A break an earlier commit made was judged when that commit landed.

apidiff loads the packages of required modules too, so `exp-validate` takes the
[private ones](../go/README.md#private-modules) by its `private` and
`privateModules` settings.

`apidiff` is built from source with the [`golang`](../go) tool module and runs
in it, since it loads packages. x/exp has no tag, so its pin follows the head of
`master`.

## Running it

<!-- BEGIN running -->

| Command                                                                      | What it does                                                      |
| :--------------------------------------------------------------------------- | :---------------------------------------------------------------- |
| [`dagger call apidiff --help`](cmd/apidiff)                                  | lists the functions of `apidiff`                                  |
| [`dagger call exp-validate --help`](cmd/validate)                            | lists the functions of `exp-validate`                             |
| [`dagger check exp-validate/exported-api`](cmd/validate/main.go#L99)         | fails when HEAD breaks a Go library's exported API unmarked       |
| [`dagger check exp-validate/planted`](cmd/validate/planted.go#L48)           | fails when the check of exported APIs misses a planted problem    |
| [`dagger generate --generator=apidiff/version -y`](cmd/apidiff/main.go#L455) | writes version.json: the first of --version, -version and version |

| Package                 | Pinned by                      | Verified by                                   | Value                                                  |
| :---------------------- | :----------------------------- | :-------------------------------------------- | :----------------------------------------------------- |
| `pkg:github/golang/exp` | `git/git`, a branch, by commit | the commit it names, which a build checks out | `master@sha1:b60be12c20010b3fc5d29fa008f89d4517932505` |

<!-- END running -->
