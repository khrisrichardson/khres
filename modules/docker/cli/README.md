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

A check takes it as a setting, `dockerConfig`, and wants the logins in the file
itself. Docker often keeps them in a credential helper instead, a program named
in `credsStore`. This setting asks that program for the login of each registry
that it names, and writes no file:

```toml
[modules.cosign-validate.settings]
dockerConfig = '''cmd://for registry in ghcr.io registry.example.com; do echo "$registry" | docker-credential-pass get; done | jq -s 'map({(.ServerURL): {auth: "\(.Username):\(.Secret)" | @base64}}) | {auths: add}' '''
```

## Running it

<!-- BEGIN running -->

| Command                                                 | What it does                           |
| :------------------------------------------------------ | :------------------------------------- |
| [`dagger call docker-config --help`](cmd/docker-config) | lists the functions of `docker-config` |

<!-- END running -->
