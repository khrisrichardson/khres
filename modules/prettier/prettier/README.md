# prettier/prettier

<!-- BEGIN modules -->

| Module     | Path                           | What it is                                                                                         |
| :--------- | :----------------------------- | :------------------------------------------------------------------------------------------------- |
| `prettier` | [`cmd/prettier`](cmd/prettier) | A Dagger module for prettier, the code formatter, from the npm package prettier pinned in env.yaml |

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

## Running it

<!-- BEGIN running -->

| Command                                                                          | What it does                                                      |
| :------------------------------------------------------------------------------- | :---------------------------------------------------------------- |
| [`dagger call prettier --help`](cmd/prettier)                                    | lists the functions of `prettier`                                 |
| [`dagger generate --generator=prettier/lock -y`](cmd/prettier/main.go#L143)      | writes the lockfile for the npm packages env.yaml pins            |
| [`dagger generate --generator=prettier/overrides -y`](cmd/prettier/main.go#L191) | writes overrides.json, the fix of each vulnerable package version |
| [`dagger generate --generator=prettier/version -y`](cmd/prettier/main.go#L451)   | writes version.json: the first of --version, -version and version |

| Pin                                      | Pinned by | Verified by                                                     | Value    |
| :--------------------------------------- | :-------- | :-------------------------------------------------------------- | :------- |
| `https://www.npmjs.com/package/prettier` | `npm/cli` | the npm registry's signature, which npm audit signatures checks | `3.10.3` |

<!-- END running -->
