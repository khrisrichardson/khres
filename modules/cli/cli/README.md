<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# cli/cli

`cli/cli` is a KRM function that keeps GitHub release asset pins at a release's
tag and the asset's digest.

| Path                             | What it is                                                   |
| :------------------------------- | :----------------------------------------------------------- |
| [`api/v1alpha1`](api/v1alpha1)   | The `Transformer` API and its CRD, which [`api`](api) embeds |
| [`cmd/transform`](cmd/transform) | The KRM function                                             |

It is named for the GitHub CLI's repository.

## How a run works

It runs as every pin transformer does, through the KRM library: see
[how a run works](../../kubernetes-sigs/kustomize#how-a-run-works).

## Setters

<details><summary>Setter forms</summary>

| Setter            | Example                    |
| :---------------- | :------------------------- |
| `${<url>}`        | `v1.14.7@sha256:823deb86…` |
| `${<url>:tag}`    | `v1.14.7`                  |
| `${<url>@digest}` | `sha256:823deb86…`         |
| `${<url>?asset}`  | `tool-linux-amd64`         |

</details>

A setter names an asset by the URL GitHub serves it at for the latest release,
and the transformer writes the release's tag and the sha256 digest GitHub
records of that asset:

```yaml
GITHUB_COM_EXAMPLE_TOOL_RELEASES_LATEST_DOWNLOAD_TOOL_LINUX_AMD64: v1.14.7@sha256:823deb86… # kpt-set: ${https://github.com/example/tool/releases/latest/download/tool-linux-amd64}
```

The asset may be a pattern, for one named after its version, such as
`gosec_*_linux_amd64.tar.gz`; it must match exactly one asset of a release. A
draft, a release without a matching asset, and an asset GitHub has no digest for
are no candidates.

## Transformer

By default the highest SemVer release wins that is neither a pre-release tag nor
marked one on GitHub. A `Transformer` resource changes the choice, with a filter
and a policy, as for the other transformers:

```yaml
apiVersion: cli.cli.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: https://github.com/example/tool/releases/latest/download/tool-linux-amd64
spec:
  policy:
    semver:
      constraints: ">= 1.14.0, < 1.15.0"
```

Its [CRD](api/v1alpha1/cli.cli.khres.dev_transformers.yaml), generated from the
Go types, gives its fields. The filter, policy and target fields every pin
transformer shares are listed once, in
[the KRM library](../../kubernetes-sigs/kustomize#fields-every-transformer-shares):

<!-- BEGIN fields -->

<details><summary>13 fields</summary>

| Field                      | Type             | Description                                                                                                                                                                                                                                                                      |
| :------------------------- | :--------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `spec.filter`              | object           | Filter limits which release tags are candidates, by regular expression or exact match. When unset, every published release whose asset has a digest is a candidate.                                                                                                              |
| `spec.follows`             | object           | Follows makes the pin the release that a file of a Git repository names at the commit its pin resolves to, such as the CodeQL bundle that a codeql-action release adopts. The pin then waits for the release-age floor only as the pin it follows does.                          |
| `spec.follows.file`        | string, required | File is the path of a JSON file in that repository.                                                                                                                                                                                                                              |
| `spec.follows.gitRef`      | string, required | GitRef is the name of a Git Transformer, or a Git repository URL, whose resolved commit the file is read at.                                                                                                                                                                     |
| `spec.follows.key`         | string, required | Key is the top-level key of the file whose value is the release's tag.                                                                                                                                                                                                           |
| `spec.githubRelease`       | object           | GitHubRelease is the release asset to read versions of.                                                                                                                                                                                                                          |
| `spec.githubRelease.asset` | string           | Asset is a pattern, in path.Match syntax, that must match exactly one asset of a release, such as gosec\_\*\_linux_amd64.tar.gz for an asset named after its version.                                                                                                            |
| `spec.githubRelease.owner` | string           | Owner is the user or organization that owns the repository.                                                                                                                                                                                                                      |
| `spec.githubRelease.repo`  | string           | Repo is the repository's name.                                                                                                                                                                                                                                                   |
| `spec.githubRelease.url`   | string           | URL is where GitHub serves the asset of the latest release, e.g. <https://github.com/example/tool/releases/latest/download/tool-linux-amd64>. It is also the setter name, and gives Owner, Repo and Asset when they are empty. The default is the name of the Transformer.       |
| `spec.mutableTags`         | boolean          | MutableTags lets a pinned tag name another digest than the one pinned, for a tag its publisher moves on purpose. Without it, a tag that names another digest than when it was pinned fails the run, since it no longer names what was reviewed; a new tag is an update as usual. |
| `spec.paths`               | list of strings  | Paths lists the YAML fields to set to the selected tag and digest, in KRM path format.                                                                                                                                                                                           |
| `spec.policy`              | object           | Policy chooses the winning tag among the candidates. When unset, the highest SemVer release that is neither a pre-release tag nor marked one on GitHub wins.                                                                                                                     |

</details>

<!-- END fields -->

A setter that names GitHub releases in any other form fails the run.

## Signatures

The transformer pins a release asset's tag and digest, and nothing more. It does
not check who signed the asset, or whether the asset is good enough to install.

## Library

<!-- BEGIN library -->

| Package                                    | What it does                                                                                                                                         | Plain Go |
| :----------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/pins`](pkg/pins)                     | Registers how the pins of a GitHub release's files are looked up, so a program that moves pins reads them when it imports this package               | no       |
| [`pkg/releases`](pkg/releases)             | Reads GitHub releases through GitHub's REST API                                                                                                      | yes      |
| [`pkg/releases/asset`](pkg/releases/asset) | Names one file of a GitHub release: its owner, repository and name, the release's tag and the file's digest, and where GitHub serves it              | yes      |
| [`pkg/runs`](pkg/runs)                     | Reads, through GitHub's REST API, whether the GitHub Actions workflow that a push started on a commit passed, and waits for a run that has not ended | yes      |

<details><summary>go get modules/cli/cli/pkg/pins</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/cli/cli/pkg/pins@$COMMIT" \
	"$at/cli/cli@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>go get modules/cli/cli</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/cli/cli@$COMMIT" \
	"$at/git/git@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>pkg/releases</summary>

Package releases reads GitHub releases through GitHub's REST API.

It is a Go package, not a Dagger module, so the cli/cli transformer reads
releases in process, with no CLI in its image, and any other Go code that
decides from a project's releases needs no Dagger call to read them.

</details>

<details><summary>pkg/releases/asset</summary>

Package asset names one file of a GitHub release: its owner, repository and
name, the release's tag and the file's digest, and where GitHub serves it.

It imports the standard library alone and reads no network, so any code that
names or checks a release's file may import it.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                                     | What it does                                                                  |
| :---------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------- |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/cli/cli changes --source=.` | runs the KRM function on the workspace, and asks before applying its changes  |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/cli/cli digest`             | prints the digest of the function's image, which its reproducible build fixes |

<!-- END running -->

GitHub's API limits unauthenticated reads to 60 an hour, so the transformer
takes a token: the one GitHub's CLI would use, as go-gh reads it, which is
`GH_TOKEN`, or else `GITHUB_TOKEN`, or else the stored login of `gh`. It depends
on no other pin transformer, so it needs no Git tags written before it.
