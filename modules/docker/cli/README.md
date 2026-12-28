<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# docker/cli

<!-- BEGIN modules -->

| Module          | Path                                     | What it is                                                                                                                          |
| :-------------- | :--------------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------- |
| `docker-config` | [`cmd/docker-config`](cmd/docker-config) | A Dagger module that writes the config.json docker login would, from which a tool that runs in a container reads its registry login |

<!-- END modules -->

A tool that runs in a container reads its registry login from Docker's
`config.json`. `docker-config` writes that file from a user name and a password,
in the form Docker's own `docker/cli` package gives it, and returns it as a
Dagger secret. So the password is on no command line, and no registry has to
answer. [`cosign`](../../sigstore/cosign) and [`syft`](../../anchore/syft) take
the file with `with-docker-config`.

## Running it

<!-- BEGIN running -->

| Command                                                 | What it does                           |
| :------------------------------------------------------ | :------------------------------------- |
| [`dagger call docker-config --help`](cmd/docker-config) | lists the functions of `docker-config` |

<!-- END running -->
