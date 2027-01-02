<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# coderabbitai/coderabbit

<!-- BEGIN modules -->

| Module       | Path                               | What it is                                                                                                                                                       |
| :----------- | :--------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `coderabbit` | [`cmd/coderabbit`](cmd/coderabbit) | A Dagger module for the CodeRabbit CLI, from the binary of its release, pinned in pinned.go, and for a CodeRabbit review of the workspace's changes, run locally |

<!-- END modules -->

`coderabbitai/coderabbit` is a KRM function that keeps CodeRabbit CLI pins at a
release's version and the digest of one of its archives, and a Dagger module
that installs the CLI at its pin and has CodeRabbit review the workspace's
changes locally.

| Path                             | What it is                                                   |
| :------------------------------- | :----------------------------------------------------------- |
| [`api/v1alpha1`](api/v1alpha1)   | The `Transformer` API and its CRD, which [`api`](api) embeds |
| [`cmd/transform`](cmd/transform) | The KRM function                                             |
| [`pkg/pins`](pkg/pins)           | How `pins apply` reads them                                  |

It is named for CodeRabbit's GitHub organization and its CLI. The CLI's source
is not public, and CodeRabbit publishes its releases outside GitHub, at
`https://cli.coderabbit.ai/releases`, so `cli/cli` cannot pin them.

## Reviewing changes

`coderabbit`'s `review` function has CodeRabbit review the workspace's
uncommitted changes, or with `--base`, every change since that commit, and
returns the CLI's review as NDJSON, one finding per line, for an agent to read:

```bash
dagger call coderabbit review --api-key=env:CODERABBIT_API_KEY
dagger call coderabbit review --api-key=env:CODERABBIT_API_KEY \
	--base="$(git merge-base origin/main HEAD)"
```

It mounts the workspace beside a copy of the repository's Git history, which the
CLI reads the changes from. The review runs on CodeRabbit's service, and the
Free plan allows a few reviews an hour. So it is a function, never a check, and
no CI job runs it.

The API key, a Dagger secret, logs the CLI in. The CLI takes a key only as an
argument: a trace shows the name of the variable that holds it, while another
process in the container could read the key. What the CLI saves of it is in
memory, and gone once the review ends.

The CLI is not open source, and the npm package `coderabbit` downloads the
binary when it is installed, so the module installs the archive the release
directory serves for the engine's platform, by its pinned digest:

```yaml
CLI_CODERABBIT_AI_RELEASES_LATEST_CODERABBIT_LINUX_X64_ZIP: 0.9.9@sha256:c3ad77b0… # kpt-set: ${https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip}
```

## How a run works

It runs as every pin transformer does, through the KRM library: see
[how a run works](../../kubernetes-sigs/kustomize#how-a-run-works).

## Setters

<details><summary>Setter forms</summary>

| Setter            | Example                  |
| :---------------- | :----------------------- |
| `${<url>}`        | `0.9.9@sha256:c3ad77b0…` |
| `${<url>:tag}`    | `0.9.9`                  |
| `${<url>@digest}` | `sha256:c3ad77b0…`       |

</details>

A setter names an archive by its URL under `latest`, and the transformer writes
the newest release's version and the sha256 digest of that archive:

```yaml
CLI_CODERABBIT_AI_RELEASES_LATEST_CODERABBIT_LINUX_X64_ZIP: 0.9.9@sha256:c3ad77b0… # kpt-set: ${https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip}
```

CodeRabbit's release directory names only its newest release, in
`latest/VERSION`, so that release is the one candidate. The digest is the one
the release's `SHA256SUMS` records of the archive, and the release is dated by
the archive's `Last-Modified`, which the release-age floor reads. A release
whose `SHA256SUMS` records no digest of the archive fails the run.

## Transformer

By default the newest release wins when its version is SemVer with no
pre-release part. A `Transformer` resource changes the choice, with a filter and
a policy, as for the other transformers:

```yaml
apiVersion: coderabbit.coderabbitai.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip
spec:
  policy:
    semver:
      constraints: "< 1.0.0"
```

With one candidate, a filter or policy that refuses the newest release leaves
none, and the run fails rather than keep a pin it can no longer read the
releases of.

Its [CRD](api/v1alpha1/coderabbit.coderabbitai.khres.dev_transformers.yaml),
generated from the Go types, gives its fields. The filter, policy and target
fields every pin transformer shares are listed once, in
[the KRM library](../../kubernetes-sigs/kustomize#fields-every-transformer-shares):

<!-- BEGIN fields -->

<details><summary>7 fields</summary>

| Field                  | Type            | Description                                                                                                                                                                                                                                                                                         |
| :--------------------- | :-------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `spec.filter`          | object          | Filter limits which versions are candidates, by regular expression or exact match. When unset, the newest release is the candidate.                                                                                                                                                                 |
| `spec.mutableTags`     | boolean         | MutableTags lets a pinned version name another digest than the one pinned, for a release its publisher replaces on purpose. Without it, a version that names another digest than when it was pinned fails the run, since it no longer names what was reviewed; a new version is an update as usual. |
| `spec.paths`           | list of strings | Paths lists the YAML fields to set to the selected version and digest, in KRM path format.                                                                                                                                                                                                          |
| `spec.policy`          | object          | Policy chooses the winning version among the candidates. When unset, the highest SemVer release that is no pre-release wins.                                                                                                                                                                        |
| `spec.release`         | object          | Release is the release archive to read versions of. CodeRabbit names only its newest release, so it is the one candidate.                                                                                                                                                                           |
| `spec.release.archive` | string          | Archive is the file name of the archive, such as coderabbit-linux-x64.zip.                                                                                                                                                                                                                          |
| `spec.release.url`     | string          | URL names the archive of the latest release, e.g. <https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip>. It is also the setter name, and gives Archive when it is empty. The default is the name of the Transformer.                                                                 |

</details>

<!-- END fields -->

A setter that names CodeRabbit's release host in any other form fails the run.

## Signatures

The transformer pins a release's version and an archive's digest, and nothing
more. CodeRabbit signs each release's `SHA256SUMS` with keys that only its
install script publishes, so the pin is verified by its digest alone. The rule
for `cli.coderabbit.ai/releases` in
[`policy.yaml`](../../sigstore/cosign/policy.yaml) skips signature verification
and says why, and `cosign-validate` fails on an archive pin with no such rule.

## Library

<!-- BEGIN library -->

| Package                      | What it does                                                                                                                                              | Plain Go |
| :--------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/archive`](pkg/archive) | Names one archive of the CodeRabbit CLI's releases, and the setters that pin it                                                                           | yes      |
| [`pkg/pins`](pkg/pins)       | Registers how the archives of the CodeRabbit CLI's releases are looked up and dated, so a program that moves pins reads them when it imports this package | no       |

<details><summary>go get modules/coderabbitai/coderabbit</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/coderabbitai/coderabbit@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>go get modules/coderabbitai/coderabbit/pkg/pins</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/coderabbitai/coderabbit/pkg/pins@$COMMIT" \
	"$at/coderabbitai/coderabbit@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>pkg/archive</summary>

Package archive names one archive of the CodeRabbit CLI's releases, and the
setters that pin it. It imports the standard library alone and reads no network.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                                                     | What it does                                                                  |
| :-------------------------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------- |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit changes --source=.` | runs the KRM function on the workspace, and asks before applying its changes  |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit digest`             | prints the digest of the function's image, which its reproducible build fixes |
| [`dagger call coderabbit --help`](cmd/coderabbit)                                                                           | lists the functions of `coderabbit`                                           |
| `dagger generate --generator=coderabbit/wolfi-lock -y`                                                                      | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins,          |

| Package                                                                                                                    | Pinned by                 | Verified by                                                         | Value                                                                                  |
| :------------------------------------------------------------------------------------------------------------------------- | :------------------------ | :------------------------------------------------------------------ | :------------------------------------------------------------------------------------- |
| `pkg:apk/wolfi/git`                                                                                                        | `alpinelinux/apk-tools`   | its repository's signing key, which apk checks                      | `2.98.0-r1`                                                                            |
| `pkg:generic/coderabbit-linux-arm64.zip?download_url=https://cli.coderabbit.ai/releases/latest/coderabbit-linux-arm64.zip` | `coderabbitai/coderabbit` | [unsigned: its digest alone](../../sigstore/cosign/policy.yaml#L80) | `1.20261221.1@sha256:ce4b2f85f30c948e620c1ab7539ef0094b474073136bc158ad99f3a6950cdfcf` |
| `pkg:generic/coderabbit-linux-x64.zip?download_url=https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip`     | `coderabbitai/coderabbit` | [unsigned: its digest alone](../../sigstore/cosign/policy.yaml#L80) | `1.20261221.1@sha256:a0dcae953eda9c555f9ceba8fc97f2096b51a3bb47d7a8021de07b96867d2dad` |

<!-- END running -->
