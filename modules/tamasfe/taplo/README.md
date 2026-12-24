# tamasfe/taplo

<!-- BEGIN modules -->

| Module            | Path                             | What it is                                                                                                    |
| :---------------- | :------------------------------- | :------------------------------------------------------------------------------------------------------------ |
| `taplo`           | [`cmd/taplo`](cmd/taplo)         | A Dagger module for taplo, the TOML toolkit, built with cargo install at the crate version pinned in env.yaml |
| `taplo-transform` | [`cmd/transform`](cmd/transform) | A Dagger module that formats the workspace's TOML with taplo                                                  |

<!-- END modules -->

`taplo fmt` formats TOML files. Its settings are in the workspace's
[`.taplo.toml`](../../../.taplo.toml). taplo can sort keys within a table, but
not the tables themselves. The module's `check` runs it as it is asked to, and
fails with what it printed:

```bash
dagger call taplo --source=. --args=fmt,--check,dagger.toml check
```

taplo is built from the `taplo-cli` crate with [`cargo`](../../rust-lang/cargo),
`--locked`, and runs on the pinned Wolfi image. Wolfi has no taplo package, and
the npm package `@taplo/cli` lags the crate.

## Formatting TOML

`taplo-transform/format` formats every hand-written TOML file, and leaves alone
the files a `.gitattributes`, at any depth, marks `linguist-generated` or
`gitlab-generated`, such as each module's `dagger-module.toml`, which Dagger's
SDK writes in its own layout. It covers `dagger.toml`, which Dagger rewrites
when it registers a module, so run it after one does:

```bash
dagger generate --generator=taplo-transform/format -y
```

taplo uses its defaults in place of a `.taplo.toml` it cannot read, and ignores
a misspelled formatting option without a word. So the generator first has taplo
judge that file by taplo's own schema, and fails on a setting the schema does
not name. It also fails when that schema lets a misspelled setting through, as
it might after an upgrade.

When it finds no TOML file to format it could not run, and its stale check
fails, since its search may be broken. A workspace always holds `dagger.toml`,
unless `.gitattributes` marks it generated. That workspace leaves this module
out.

## Running it

<!-- BEGIN running -->

| Command                                                                              | What it does                                    |
| :----------------------------------------------------------------------------------- | :---------------------------------------------- |
| [`dagger call taplo --help`](cmd/taplo)                                              | lists the functions of `taplo`                  |
| [`dagger call taplo-transform --help`](cmd/transform)                                | lists the functions of `taplo-transform`        |
| [`dagger generate --generator=taplo-transform/format -y`](cmd/transform/main.go#L39) | formats every hand-written TOML file with taplo |

| Package               | Pinned by         | Verified by             | Value    |
| :-------------------- | :---------------- | :---------------------- | :------- |
| `pkg:cargo/taplo-cli` | `rust-lang/cargo` | the checksum the crates | `0.10.0` |

<!-- END running -->
