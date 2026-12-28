<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# siderolabs/image-factory

<!-- BEGIN modules -->

| Module                   | Path                                     | What it is                                                                                                                                     |
| :----------------------- | :--------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------- |
| `image-factory`          | [`cmd/image-factory`](cmd/image-factory) | A Dagger module that runs Sidero Labs' Image Factory, which builds Talos boot media and installer images from a schematic, as a Dagger service |
| `image-factory-validate` | [`cmd/validate`](cmd/validate)           | A Dagger module that checks the Image Factory starts and stores a schematic, with its registry                                                 |

<!-- END modules -->

The factory keeps its defaults where they read: it pulls Talos's images from
ghcr.io and verifies Sidero's signatures on them. Everything it writes, the
schematics, the installer images and its cached assets, goes to a
[zot](../../project-zot/zot) registry bound beside it instead of ghcr.io, so a
run publishes nothing and starts empty. The registry serves over TLS with a
certificate made for it, which only the factory trusts. It signs its cached
assets with a new ECDSA P-256 key unless it is given one, and serves on port
8080 over HTTP, without authentication, which the factory leaves off unless
configured.

The factory puts the URL it is reached at in the links and redirects it returns,
so it is told the name it is bound under, `--host`, and serves at
`http://<host>:8080`. To run it on its own and reach it from the host:

```bash
dagger call image-factory --host=localhost service up --ports=8080:8080
```

`image-factory-validate/schematic` checks that it starts and stores a schematic:
it posts the schematic with no customizations and expects the ID the factory's
API documentation gives for it.

## Running it

<!-- BEGIN running -->

| Command                                                                     | What it does                                                                     |
| :-------------------------------------------------------------------------- | :------------------------------------------------------------------------------- |
| [`dagger call image-factory --help`](cmd/image-factory)                     | lists the functions of `image-factory`                                           |
| [`dagger call image-factory service up`](cmd/image-factory/main.go#L95)     | runs `image-factory` on its own, reachable from the host on the ports it exposes |
| [`dagger call image-factory-validate --help`](cmd/validate)                 | lists the functions of `image-factory-validate`                                  |
| [`dagger check image-factory-validate/schematic`](cmd/validate/main.go#L47) | fails when the factory does not start and store a schematic                      |

| Package                                                                 | Pinned by                     | Verified by                                                                            | Value                                                                            |
| :---------------------------------------------------------------------- | :---------------------------- | :------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------- |
| `pkg:oci/image-factory?repository_url=ghcr.io/siderolabs/image-factory` | `google/go-containerregistry` | [keyless, by an `accounts.google.com` identity](../../sigstore/cosign/policy.yaml#L34) | `v1.9.0@sha256:763e3a73a1a700fc729238c7220c78d7d31143fce53800f7345211edf8cc89d7` |

<!-- END running -->
