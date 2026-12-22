# conventional-changelog/commitlint

<!-- BEGIN modules -->

| Module       | Path                               | What it is                                                                                                    |
| :----------- | :--------------------------------- | :------------------------------------------------------------------------------------------------------------ |
| `commitlint` | [`cmd/commitlint`](cmd/commitlint) | A Dagger module for commitlint, the commit message linter, from the npm package commitlint pinned in env.yaml |

<!-- END modules -->

[`generate`](../../../.dagger/modules/generate) wrote the `commitlint` module.
It installs `commitlint` from the npm package
[`commitlint`](https://www.npmjs.com/package/commitlint), with `npm ci` from the
`package.json` and `package-lock.json` its `commitlint/lock` generator writes
for every npm package `env.yaml` pins. Its `commitlint/overrides` generator,
which the weekly update runs, writes `overrides.json`: each version in the lock
that a vulnerability osv.dev knows affects, to the version that fixes it, which
the lock then installs instead, at the version pinned in
[`cmd/commitlint/env.yaml`](cmd/commitlint/env.yaml).

## Running it

<!-- BEGIN running -->

| Command                                                                              | What it does                                                      |
| :----------------------------------------------------------------------------------- | :---------------------------------------------------------------- |
| [`dagger call commitlint --help`](cmd/commitlint)                                    | lists the functions of `commitlint`                               |
| [`dagger generate --generator=commitlint/lock -y`](cmd/commitlint/main.go#L136)      | writes the lockfile for the npm packages env.yaml pins            |
| [`dagger generate --generator=commitlint/overrides -y`](cmd/commitlint/main.go#L184) | writes overrides.json, the fix of each vulnerable package version |
| [`dagger generate --generator=commitlint/version -y`](cmd/commitlint/main.go#L444)   | writes version.json: the first of --version, -version and version |

| Pin                                                             | Pinned by | Verified by                                                     | Value    |
| :-------------------------------------------------------------- | :-------- | :-------------------------------------------------------------- | :------- |
| `https://www.npmjs.com/package/@commitlint/config-conventional` | `npm/cli` | the npm registry's signature, which npm audit signatures checks | `21.3.0` |
| `https://www.npmjs.com/package/commitlint`                      | `npm/cli` | the npm registry's signature, which npm audit signatures checks | `21.3.0` |

<!-- END running -->
