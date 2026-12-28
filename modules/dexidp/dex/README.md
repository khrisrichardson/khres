<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# dexidp/dex

<!-- BEGIN modules -->

| Module | Path                 | What it is                                                                                                                        |
| :----- | :------------------- | :-------------------------------------------------------------------------------------------------------------------------------- |
| `dex`  | [`cmd/dex`](cmd/dex) | A Dagger module that runs Dex, an OpenID Connect provider, as a Dagger service, with one client and nothing stored beyond the run |

<!-- END modules -->

Omni signs its users in through an OpenID Connect provider and starts only with
one configured. Dex serves that role, as Omni's own integration tests use it. It
serves its issuer, `http://<host>:5556/dex`, over HTTP to one client, whose
secret it reads from its environment rather than its configuration file. It
keeps its state in memory, so every run starts empty. Dex starts only with a
connector, so its password database is the one, and it holds no users: nothing
signs in through it, since Omni's clients use a service account.

## Running it

<!-- BEGIN running -->

| Command                                             | What it does                                                           |
| :-------------------------------------------------- | :--------------------------------------------------------------------- |
| [`dagger call dex --help`](cmd/dex)                 | lists the functions of `dex`                                           |
| [`dagger call dex service up`](cmd/dex/main.go#L72) | runs `dex` on its own, reachable from the host on the ports it exposes |

| Package                                         | Pinned by                     | Verified by                                                                          | Value                                                                             |
| :---------------------------------------------- | :---------------------------- | :----------------------------------------------------------------------------------- | :-------------------------------------------------------------------------------- |
| `pkg:oci/dex?repository_url=ghcr.io/dexidp/dex` | `google/go-containerregistry` | [keyless, by `dexidp/dex`'s `artifacts.yaml`](../../sigstore/cosign/policy.yaml#L40) | `v2.46.1@sha256:65b72ca0f4b0bf6d4ada84ec21da8851782563404ac7b8f926923d27ceced9ab` |

<!-- END running -->
