# tamasfe/taplo

<!-- BEGIN modules -->

| Module  | Path                     | What it is                                                                                                    |
| :------ | :----------------------- | :------------------------------------------------------------------------------------------------------------ |
| `taplo` | [`cmd/taplo`](cmd/taplo) | A Dagger module for taplo, the TOML toolkit, built with cargo install at the crate version pinned in env.yaml |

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

## Running it

<!-- BEGIN running -->

| Command                                 | What it does                   |
| :-------------------------------------- | :----------------------------- |
| [`dagger call taplo --help`](cmd/taplo) | lists the functions of `taplo` |

| Package               | Pinned by         | Verified by             | Value    |
| :-------------------- | :---------------- | :---------------------- | :------- |
| `pkg:cargo/taplo-cli` | `rust-lang/cargo` | the checksum the crates | `0.10.0` |

<!-- END running -->
