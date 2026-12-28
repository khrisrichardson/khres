<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# spf13/cobra

<!-- BEGIN modules -->

| Module           | Path                           | What it is                                                                                                                                                                                                                      |
| :--------------- | :----------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `cobra-generate` | [`cmd/generate`](cmd/generate) | A Dagger module that writes bindings for a Cobra CLI: one method per subcommand, or one for the root command of a CLI with none, discovered by walking the CLI's hidden \_\_complete command inside the tool's own pinned image |

<!-- END modules -->

Its bindings are a `commands.gen.go`, so they match the pinned version exactly.
Methods are sorted, so the output does not depend on the order the CLI lists
them in.

`Render` renders the bindings for any command tree.

## Running it

<!-- BEGIN running -->

| Command                                             | What it does                            |
| :-------------------------------------------------- | :-------------------------------------- |
| [`dagger call cobra-generate --help`](cmd/generate) | lists the functions of `cobra-generate` |

<!-- END running -->
