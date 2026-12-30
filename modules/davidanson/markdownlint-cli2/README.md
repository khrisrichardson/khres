<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# davidanson/markdownlint-cli2

<!-- BEGIN modules -->

| Module                       | Path                                   | What it is                                                                                                                               |
| :--------------------------- | :------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------- |
| `markdownlint`               | [`cmd/markdownlint`](cmd/markdownlint) | A Dagger module for markdownlint-cli2, the Markdown linter, from the npm package markdownlint-cli2 pinned in pinned.go                   |
| `markdownlint-cli2-validate` | [`cmd/validate`](cmd/validate)         | A Dagger module that checks the workspace's Markdown, relative links included, with markdownlint-cli2, and the width of its shell blocks |

<!-- END modules -->

Prettier owns the layout of the Markdown here, and markdownlint its structure:
heading levels, link fragments, fenced code without a language. The workspace's
[`.markdownlint-cli2.yaml`](../../../.markdownlint-cli2.yaml) extends
markdownlint's own `style/prettier` preset, which turns off the rules Prettier
decides, so the two never disagree.

markdownlint checks a link's fragment only within its own file. The
[`markdownlint-rule-relative-links`](https://www.npmjs.com/package/markdownlint-rule-relative-links)
custom rule checks the rest: that every relative link names a file that exists,
and a heading or line in it, so a moved file or a renamed heading fails the
check instead of a reader.

[`generate`](../../../.dagger/modules/generate) wrote the `markdownlint` module.
The [`npm`](../../npm/cli) module installs it from the lock that
`markdownlint/lock` writes, with the custom rule beside the CLI.

```bash
dagger check markdownlint-cli2-validate/lint
dagger call markdownlint --source=. --args=:README.md run
```

## Library

<!-- BEGIN library -->

| Package                                      | What it does                                                                                                                                                                       | Plain Go |
| :------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/markdown`](pkg/markdown)               | Registers hand-written Markdown with the engine's discovery                                                                                                                        | no       |
| [`pkg/markdown/fenced`](pkg/markdown/fenced) | Finds the fenced code blocks of Markdown, by the language each names, and writes other code in their place, so that a formatter of a language can format what Markdown holds of it | yes      |

<details><summary>go get modules/davidanson/markdownlint-cli2/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/davidanson/markdownlint-cli2/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT"
```

</details>

<details><summary>pkg/markdown</summary>

Package markdown registers hand-written Markdown with the engine's discovery.

It registers Files, the Markdown as a collection, each file an item a check runs
for on its own.

It rests on the engine's discovery, git attributes and tree packages, and reads
a tree.Tree, with no Dagger in it.

</details>

<details><summary>pkg/markdown/fenced</summary>

Package fenced finds the fenced code blocks of Markdown, by the language each
names, and writes other code in their place, so that a formatter of a language
can format what Markdown holds of it.

It finds them with goldmark, a CommonMark parser, so a block is what the
specification says one is: fenced with backticks or tildes, three or more, and
in a list or a block quote too.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                       | What it does                                                                   |
| :-------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------- |
| [`dagger call markdownlint --help`](cmd/markdownlint)                                         | lists the functions of `markdownlint`                                          |
| [`dagger call markdownlint-cli2-validate --help`](cmd/validate)                               | lists the functions of `markdownlint-cli2-validate`                            |
| [`dagger check markdownlint-cli2-validate/documents/shell-width`](cmd/validate/width.go#L108) | fails when a shell block in the Markdown file has a line past Prettier's width |
| [`dagger check markdownlint-cli2-validate/lint`](cmd/validate/main.go#L40)                    | fails when markdownlint reports a problem in the Markdown, or there is none    |
| [`dagger check markdownlint-cli2-validate/planted`](cmd/validate/planted.go#L47)              | fails when a check of this module misses a planted problem                     |
| [`dagger generate --generator=markdownlint/lock -y`](cmd/markdownlint/main.go#L141)           | writes the lockfile for the npm packages pinned.go pins                        |
| [`dagger generate --generator=markdownlint/overrides -y`](cmd/markdownlint/main.go#L189)      | writes overrides.json, the fix of each vulnerable package version              |
| [`dagger generate --generator=markdownlint/version -y`](cmd/markdownlint/main.go#L447)        | writes version.json: the first of --version, -version and version              |

| Package                                     | Pinned by | Verified by                                                     | Value    |
| :------------------------------------------ | :-------- | :-------------------------------------------------------------- | :------- |
| `pkg:npm/markdownlint-cli2`                 | `npm/cli` | the npm registry's signature, which npm audit signatures checks | `0.25.0` |
| `pkg:npm/markdownlint-cli2-formatter-sarif` | `npm/cli` | the npm registry's signature, which npm audit signatures checks | `0.0.5`  |
| `pkg:npm/markdownlint-rule-relative-links`  | `npm/cli` | the npm registry's signature, which npm audit signatures checks | `5.1.4`  |

<!-- END running -->
