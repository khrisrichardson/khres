<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# alecthomas/kong

<!-- BEGIN modules -->

| Module          | Path                           | What it is                                                                                                                                                                            |
| :-------------- | :----------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `kong-generate` | [`cmd/generate`](cmd/generate) | A Dagger module that writes bindings for a kong CLI: one method per command, with the command's own flags, read from the help kong prints for each inside the tool's own pinned image |

<!-- END modules -->

Its bindings are a `commands.gen.go`, rendered with
[`cobra-generate`](../../spf13/cobra).

Kong describes a CLI only in its help, so the generator reads that: the CLI's
own for the commands, and each command's for its flags. A flag's type is what
the help shows of it: a whole number, a list, a boolean or else text, which is a
list too when the flag's usage calls it repeatable. A file or a directory looks
like text there, so a tool's `tool.yaml` types those under `flags`.

Three kinds of flag are not bound as they are:

- One the CLI itself has, such as `--log-level`, which every command would
  repeat.
- One whose name ends in a secret's word, such as `--token`, until `tool.yaml`
  types it as a secret, or as text when it takes none.
- One with an optional value, such as `--redact` or `--redact=50`, which kong
  prints as a boolean, unless `tool.yaml` types it as text.

## Running it

<!-- BEGIN running -->

| Command                                            | What it does                           |
| :------------------------------------------------- | :------------------------------------- |
| [`dagger call kong-generate --help`](cmd/generate) | lists the functions of `kong-generate` |

<!-- END running -->
