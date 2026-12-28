<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# dprint/dprint

<!-- BEGIN modules -->

| Module             | Path                             | What it is                                                                                                                         |
| :----------------- | :------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------- |
| `dprint`           | [`cmd/dprint`](cmd/dprint)       | A Dagger module for dprint, the code formatter whose plugins format each language, from the npm package dprint pinned in pinned.go |
| `dprint-transform` | [`cmd/transform`](cmd/transform) | A Dagger module that formats the workspace's TOML with dprint                                                                      |

<!-- END modules -->

[`generate`](../../../.dagger/modules/generate) wrote the `dprint` module. It
installs `dprint` from the npm package
[`dprint`](https://www.npmjs.com/package/dprint), with `npm ci` from the
`package.json` and `package-lock.json` its `dprint/lock` generator writes for
every npm package `pinned.go` pins. Its `dprint/overrides` generator, which the
weekly update runs, writes `overrides.json`: each version in the lock that a
vulnerability osv.dev knows affects, to the version that fixes it, which the
lock then installs instead, at the version pinned in
[`cmd/dprint/pinned.go`](cmd/dprint/pinned.go).

## Formatting TOML

`dprint-transform/format` formats every hand-written TOML file with dprint's
plugin for TOML. It leaves alone the files a `.gitattributes`, at any depth,
marks `linguist-generated` or `gitlab-generated`, such as each module's
`dagger-module.toml`, which Dagger's SDK writes in its own layout. It covers
`dagger.toml`, which Dagger rewrites when it registers a module, so run it after
one does:

```bash
dagger generate --generator=dprint-transform/format -y
```

Its settings are in the workspace's [`dprint.json`](../../../dprint.json), below
`toml`, and dprint fails on one it does not know. The plugin is an npm package
that `pinned.go` pins beside dprint, so a run downloads none. `dprint.json`
names no plugin, so dprint installed on a host needs the plugin's path, as this
module gives it, with `--plugins`.

When it finds no TOML file to format it could not run, and its stale check
fails, since its search may be broken.

## Running it

<!-- BEGIN running -->

| Command                                                                               | What it does                                                      |
| :------------------------------------------------------------------------------------ | :---------------------------------------------------------------- |
| [`dagger call dprint --help`](cmd/dprint)                                             | lists the functions of `dprint`                                   |
| [`dagger call dprint-transform --help`](cmd/transform)                                | lists the functions of `dprint-transform`                         |
| [`dagger generate --generator=dprint-transform/format -y`](cmd/transform/main.go#L47) | formats every hand-written TOML file with dprint                  |
| [`dagger generate --generator=dprint/lock -y`](cmd/dprint/main.go#L141)               | writes the lockfile for the npm packages pinned.go pins           |
| [`dagger generate --generator=dprint/overrides -y`](cmd/dprint/main.go#L189)          | writes overrides.json, the fix of each vulnerable package version |
| [`dagger generate --generator=dprint/version -y`](cmd/dprint/main.go#L447)            | writes version.json: the first of --version, -version and version |

| Package                | Pinned by | Verified by                                                     | Value    |
| :--------------------- | :-------- | :-------------------------------------------------------------- | :------- |
| `pkg:npm/@dprint/toml` | `npm/cli` | the npm registry's signature, which npm audit signatures checks | `0.11.3` |
| `pkg:npm/dprint`       | `npm/cli` | the npm registry's signature, which npm audit signatures checks | `0.67.2` |

<!-- END running -->
