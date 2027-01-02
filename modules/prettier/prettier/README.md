<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# prettier/prettier

<!-- BEGIN modules -->

| Module               | Path                             | What it is                                                                                          |
| :------------------- | :------------------------------- | :-------------------------------------------------------------------------------------------------- |
| `prettier`           | [`cmd/prettier`](cmd/prettier)   | A Dagger module for prettier, the code formatter, from the npm package prettier pinned in pinned.go |
| `prettier-transform` | [`cmd/transform`](cmd/transform) | A Dagger module that formats the workspace's Markdown with Prettier                                 |

<!-- END modules -->

[`generate`](../../../.dagger/modules/generate) wrote the `prettier` module. The
[`npm`](../../npm/cli) module installs it from the lock that `prettier/lock`
writes.

Prettier formats Markdown only here; Go, TOML and YAML have their own
formatters. Its settings are in the workspace's
[`.prettierrc.yaml`](../../../.prettierrc.yaml): prose is wrapped at 80 columns,
so a file reads well without a preview. Tables are aligned, and code blocks are
left alone.

```bash
dagger call prettier --source=. --args=--check,README.md check
```

## Formatting Markdown

`prettier-transform/format` formats every hand-written Markdown file, and leaves
alone the files a `.gitattributes`, at any depth, marks `linguist-generated` or
`gitlab-generated`, and those `.prettierignore` or `.gitignore` names:

```bash
dagger generate --generator=prettier-transform/format -y
```

Prettier takes its options from the files it reads by itself: `.prettierrc`,
`prettier.config`, `package.json` and `.editorconfig`. The generator holds those
and the Markdown alone, so a configuration that imports another file, or a
plugin, does not work with it. Prettier only warns of an option it does not
know, such as a misspelled one, and uses the default. So the generator reads its
warnings and fails naming the option. Each run also formats a small file with an
unknown option, apart from the workspace, and fails when it does not know the
warning, as after an upgrade that words it differently.

When it finds no Markdown file to format it could not run, and its stale check
fails, since its search may be broken. A workspace with no hand-written Markdown
leaves this module out of its `dagger.toml`, and so does a change that removes
the last Markdown file.

Other formatters lay out the code in Markdown.
[`reconcile`](../../khrisrichardson/khres/cmd/reconcile) runs each on what the
last wrote. A plain `dagger generate` runs them at once, and when two of them
change one file, it refuses with `conflict between changesets` and writes
nothing. There, run them one at a time, each with its own `--generator`.

## Running it

<!-- BEGIN running -->

| Command                                                                                 | What it does                                                      |
| :-------------------------------------------------------------------------------------- | :---------------------------------------------------------------- |
| [`dagger call prettier --help`](cmd/prettier)                                           | lists the functions of `prettier`                                 |
| [`dagger call prettier-transform --help`](cmd/transform)                                | lists the functions of `prettier-transform`                       |
| [`dagger generate --generator=prettier-transform/format -y`](cmd/transform/main.go#L51) | formats every hand-written Markdown file with Prettier            |
| [`dagger generate --generator=prettier/lock -y`](cmd/prettier/main.go#L141)             | writes the lockfile for the npm packages pinned.go pins           |
| [`dagger generate --generator=prettier/overrides -y`](cmd/prettier/main.go#L189)        | writes overrides.json, the fix of each vulnerable package version |
| [`dagger generate --generator=prettier/version -y`](cmd/prettier/main.go#L447)          | writes version.json: the first of --version, -version and version |

| Package            | Pinned by | Verified by                                                     | Value    |
| :----------------- | :-------- | :-------------------------------------------------------------- | :------- |
| `pkg:npm/prettier` | `npm/cli` | the npm registry's signature, which npm audit signatures checks | `3.10.3` |

<!-- END running -->
