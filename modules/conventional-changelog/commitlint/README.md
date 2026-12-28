<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# conventional-changelog/commitlint

<!-- BEGIN modules -->

| Module                | Path                               | What it is                                                                                                     |
| :-------------------- | :--------------------------------- | :------------------------------------------------------------------------------------------------------------- |
| `commitlint`          | [`cmd/commitlint`](cmd/commitlint) | A Dagger module for commitlint, the commit message linter, from the npm package commitlint pinned in pinned.go |
| `commitlint-validate` | [`cmd/validate`](cmd/validate)     | A Dagger module that checks the message of the repository's last commit with commitlint                        |

<!-- END modules -->

[`generate`](../../../.dagger/modules/generate) wrote the `commitlint` module.
It installs `commitlint` from the npm package
[`commitlint`](https://www.npmjs.com/package/commitlint), with `npm ci` from the
`package.json` and `package-lock.json` its `commitlint/lock` generator writes
for every npm package `pinned.go` pins. Its `commitlint/overrides` generator,
which the weekly update runs, writes `overrides.json`: each version in the lock
that a vulnerability osv.dev knows affects, to the version that fixes it, which
the lock then installs instead, at the version pinned in
[`cmd/commitlint/pinned.go`](cmd/commitlint/pinned.go).

## commitlint-validate

The `commitlint-validate/commits` check runs commitlint on the message of the
commit at HEAD, against the workspace's
[`.commitlintrc.yaml`](../../../.commitlintrc.yaml): the rules of
[`@commitlint/config-conventional`](https://www.npmjs.com/package/@commitlint/config-conventional),
a required body and a DCO sign-off.

commitlint reads the message as its author wrote it. A squash merge on GitHub
appends the pull request's number to the header, as in `(#31)`; the check
removes that suffix first, so a header that met the limit in its pull request
meets it on `main` too.

commitlint runs with `--strict`, under which its exit status tells a broken rule
from a failure of its own. A workspace with no configuration, or with one
commitlint cannot read, could not be checked, and fails.

## Running it

<!-- BEGIN running -->

| Command                                                                              | What it does                                                      |
| :----------------------------------------------------------------------------------- | :---------------------------------------------------------------- |
| [`dagger call commitlint --help`](cmd/commitlint)                                    | lists the functions of `commitlint`                               |
| [`dagger call commitlint-validate --help`](cmd/validate)                             | lists the functions of `commitlint-validate`                      |
| [`dagger check commitlint-validate/commits`](cmd/validate/main.go#L55)               | fails when HEAD's message breaks the workspace's commitlint rules |
| [`dagger check commitlint-validate/planted`](cmd/validate/planted.go#L44)            | fails when a check of this module misses a planted problem        |
| [`dagger generate --generator=commitlint/lock -y`](cmd/commitlint/main.go#L141)      | writes the lockfile for the npm packages pinned.go pins           |
| [`dagger generate --generator=commitlint/overrides -y`](cmd/commitlint/main.go#L189) | writes overrides.json, the fix of each vulnerable package version |
| [`dagger generate --generator=commitlint/version -y`](cmd/commitlint/main.go#L447)   | writes version.json: the first of --version, -version and version |

| Package                                   | Pinned by | Verified by                                                     | Value    |
| :---------------------------------------- | :-------- | :-------------------------------------------------------------- | :------- |
| `pkg:npm/@commitlint/config-conventional` | `npm/cli` | the npm registry's signature, which npm audit signatures checks | `21.3.0` |
| `pkg:npm/commitlint`                      | `npm/cli` | the npm registry's signature, which npm audit signatures checks | `21.3.0` |

<!-- END running -->
