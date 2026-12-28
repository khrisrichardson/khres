<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# siderolabs/discovery-service

<!-- BEGIN modules -->

| Module              | Path                                             | What it is                                                                                                                                         |
| :------------------ | :----------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------- |
| `discovery-service` | [`cmd/discovery-service`](cmd/discovery-service) | A Dagger module that runs Sidero Labs' discovery service, the cluster membership and KubeSpan peer registry Talos nodes share, as a Dagger service |

<!-- END modules -->

Talos uses the public instance at `discovery.talos.dev` unless its machine
config names another. A cluster booted for a test should not register outside
the run, and should not see members an earlier run registered there under the
same cluster ID. So a test cluster's nodes use this service instead, bound under
its default name, with a patch that replaces the `DiscoveryServiceConfig`
document `talosctl gen config` writes. The patch names the module's `URL`:

```yaml
apiVersion: v1alpha1
kind: DiscoveryServiceConfig
name: default
endpoint: http://discovery-service:3000
```

The service serves gRPC on port 3000 without TLS, and Talos connects to an
`http://` endpoint without TLS. It keeps its registry in memory, with snapshots
off, so every run starts empty.

## Running it

<!-- BEGIN running -->

| Command                                                                         | What it does                                                                         |
| :------------------------------------------------------------------------------ | :----------------------------------------------------------------------------------- |
| [`dagger call discovery-service --help`](cmd/discovery-service)                 | lists the functions of `discovery-service`                                           |
| [`dagger call discovery-service service up`](cmd/discovery-service/main.go#L52) | runs `discovery-service` on its own, reachable from the host on the ports it exposes |

| Package                                                                         | Pinned by                     | Verified by                                                                            | Value                                                                            |
| :------------------------------------------------------------------------------ | :---------------------------- | :------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------- |
| `pkg:oci/discovery-service?repository_url=ghcr.io/siderolabs/discovery-service` | `google/go-containerregistry` | [keyless, by an `accounts.google.com` identity](../../sigstore/cosign/policy.yaml#L34) | `v1.1.4@sha256:fea20481e880be858e2695bb913f102b34c099f2d1c66bcbcc1c62989201e36e` |

<!-- END running -->
