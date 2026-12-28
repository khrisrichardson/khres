<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# alecthomas/kingpin

<!-- BEGIN modules -->

| Module             | Path                           | What it is                                                                                                                                                            |
| :----------------- | :----------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `kingpin-generate` | [`cmd/generate`](cmd/generate) | A Dagger module that writes bindings for a kingpin CLI: one method per command, read from the tree kingpin prints with --help-long inside the tool's own pinned image |

<!-- END modules -->

Its bindings are a `commands.gen.go`, rendered with
[`cobra-generate`](../../spf13/cobra).

## Running it

<!-- BEGIN running -->

| Command                                               | What it does                              |
| :---------------------------------------------------- | :---------------------------------------- |
| [`dagger call kingpin-generate --help`](cmd/generate) | lists the functions of `kingpin-generate` |

<!-- END running -->
