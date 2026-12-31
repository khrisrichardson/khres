<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# renovatebot/renovate

<!-- BEGIN modules -->

| Module     | Path                           | What it is                                                                                                                                 |
| :--------- | :----------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------- |
| `renovate` | [`cmd/renovate`](cmd/renovate) | A Dagger module that runs Renovate, which looks up what is newer than the packages a source tree depends on, with no account and no server |

<!-- END modules -->

Renovate reads which packages a source tree depends on and looks up what is
newer. This runs it on a directory, on its local platform, which needs no
account and never writes to the directory. The directory holds its own
configuration, such as a `renovate.json`:

```bash
dagger call renovate --source=. lookup report export --path report.json
```

Renovate exits with 0 when a registry refuses it, and its report then names no
package at all. So `lookup` returns the log beside the report: read the result
of its `Repository finished` line first. A caller that wants one registry's
refusal to cost only its own packages asks each registry in a run of its own.

When a Git server refuses, Renovate exits with 1 and its report names every
other package. So `lookup` returns both files whatever the exit code is, with
the code beside them as `exit-code`.

GitHub's API allows few reads without a token. `with-git-hub-token` takes one,
which needs no permission.

A private registry wants a login, and Docker Hub allows more with one.
`with-login` takes the login of one registry, and may be called again for
another:

```bash
dagger call renovate --source=. \
	with-login --registry=registry.example.com --username=reader \
	--password=env://REGISTRY_PASSWORD \
	lookup report export --path report.json
```

The login goes to that host alone, and is in neither the report nor the log.

A private npm registry wants a token. `with-npm-token` takes that of the
registry at one address, and it goes to what is under that address alone:

```bash
dagger call renovate --source=. \
	with-npm-token --registry=https://npm.example.com/team \
	--token=env://NPM_TOKEN \
	lookup report export --path report.json
```

`with-git-login` takes the login to a Git server, for the tags and branches that
Renovate reads there by https:

```bash
dagger call renovate --source=. \
	with-git-login --host=git.example.com --username=reader \
	--password=env://GIT_PASSWORD \
	lookup report export --path report.json
```

The login is for the repositories that this server serves itself. Whether one
redirects to another server is not checked, so give it for none that does.

A registry whose certificate is of an authority of your own needs that
authority's root. `with-registry-certificates` takes a folder with the layout of
Docker's [`certs.d`](https://docs.docker.com/engine/security/certificates/), as
`certs.d/registry.example.com:5000/ca.crt`:

```bash
dagger call renovate --source=. \
	with-registry-certificates --certificates=./certs.d \
	lookup report export --path report.json
```

Each root counts for the host that its folder names, beside the public ones, and
for the hosts that a registry there redirects to, since Renovate asks both by
one rule. A host that issues the registry's tokens needs a folder of its own. Of
a registry whose certificate is refused, Renovate reports `no-result`, and logs
why for debugging alone. Git servers are not supported, nor is a client's
certificate.

Renovate warns of each request to an internal address, as a registry of a
private network has, and says that a later major version refuses them.
`with-internal-host` permits one host.

Renovate is licensed under the AGPL-3.0. It runs here as a program in its own
image, unchanged, and no module links to it.

## Running it

<!-- BEGIN running -->

| Command                                       | What it does                      |
| :-------------------------------------------- | :-------------------------------- |
| [`dagger call renovate --help`](cmd/renovate) | lists the functions of `renovate` |

| Package                                                        | Pinned by                     | Verified by                                                                               | Value                                                                             |
| :------------------------------------------------------------- | :---------------------------- | :---------------------------------------------------------------------------------------- | :-------------------------------------------------------------------------------- |
| `pkg:oci/renovate?repository_url=ghcr.io/renovatebot/renovate` | `google/go-containerregistry` | [keyless, by `renovatebot/renovate`'s `build.yml`](../../sigstore/cosign/policy.yaml#L68) | `45.44.5@sha256:cd8c4b60e1fd612ad9d571919d31b55c8c628c1535fb3bd3801a8a105cf25d51` |

<!-- END running -->
