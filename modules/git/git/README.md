<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# git/git

<!-- BEGIN modules -->

| Module         | Path                           | What it is                                                                                                       |
| :------------- | :----------------------------- | :--------------------------------------------------------------------------------------------------------------- |
| `git-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace for what a working tree leaves behind that should never reach a commit |

<!-- END modules -->

`git/git` is a KRM function that keeps Git tag pins current. It reads the
references of a Git repository, picks the newest one that matches a filter and
policy, and writes it into YAML through `# kpt-set` setters and field paths.

| Path                                   | What it is                                                                         |
| :------------------------------------- | :--------------------------------------------------------------------------------- |
| [`api/v1alpha1`](api/v1alpha1)         | The `Transformer` API and its CRD, which [`api`](api) embeds                       |
| [`cmd/transform`](cmd/transform)       | The KRM function                                                                   |
| [`examples/package`](examples/package) | A package whose pin the published image rewrites in place, as a container function |

## How a run works

It runs as every pin transformer does, through the KRM library: see
[how a run works](../../kubernetes-sigs/kustomize#how-a-run-works). What is its
own is its source, and how it picks a version from it:

```mermaid
flowchart LR
    setter["a setter or Transformer<br/>names a repository"] --> refs["list its references<br/>with go-git"]
    refs --> pinned{"ref.name<br/>pinned?"}
    pinned -->|"a tag or commit"| write
    pinned -->|"a branch"| walk["its newest commit<br/>by the cutoff"]
    pinned -->|no| filter["SemVer filter, or versions<br/>read from tag names"]
    filter --> policy["policy"]
    policy --> floor["the newest one<br/>published by the cutoff"]
    walk --> write
    floor --> write["write the tag, a part of it,<br/>or its commit"]
```

Under the [release-age floor](../../kubernetes-sigs/kustomize#how-a-run-works),
a tag's publication time is its GitHub release's, for a github.com repository
that publishes one. Otherwise it is the annotated tag's tagger time, or the
commit's committer time for a lightweight tag, each read with a one-commit
fetch. A pinned branch moves to the newest commit along its first parents
committed by the cutoff; the run fetches the branch's history only when its head
is newer. Whoever tags or commits writes their own time, so a Git time can be
forged: only a GitHub release's time is GitHub's own. A tag or commit pinned by
name, and a Transformer with `mutableTags: true`, do not wait.

## Setters

<details><summary>Setter forms</summary>

| Setter                                                    | Example                                           |
| :-------------------------------------------------------- | :------------------------------------------------ |
| `${<url>}`                                                | `v1.2.3-beta.1`                                   |
| `${<url>?semver/major}`                                   | `1`                                               |
| `${<url>?semver/minor}`                                   | `2`                                               |
| `${<url>?semver/patch}`                                   | `3`                                               |
| `${<url>?semver/major.minor}`                             | `1.2`                                             |
| `${<url>?semver/major.minor.patch}`                       | `1.2.3`                                           |
| `${<url>?semver/prerelease}`                              | `beta.1`                                          |
| `${<url>?semver/metadata}`                                | `build.42`                                        |
| `${<url>?semver/original}`                                | `v1.2.3-beta.1`                                   |
| `${<url>?semver/string}`                                  | `1.2.3-beta.1`                                    |
| `${<url>?ref/name/short}`                                 | `v1.2.3-beta.1`                                   |
| `${<url>?ref/name/string}`                                | `refs/tags/v1.2.3-beta.1`                         |
| `${<url>?ref/hash/short}`                                 | `a1b2c3d`                                         |
| `${<url>?ref/hash/string}`                                | the full commit hash                              |
| `${<url>?ref/target/short}`, `${<url>?ref/target/string}` | the target of a symbolic reference, or the commit |

</details>

A setter is a `# kpt-set` comment naming the repository URL. The transformer
finds the setters itself, so a pin needs no other configuration:

```yaml
GITHUB_COM_EXAMPLE_TOOL_GIT: v1.14.7 # kpt-set: ${https://github.com/example/tool.git}
```

It tracks the newest SemVer tag. For a monorepo, a subpath after `.git` tracks
the tags under it:
`${https://github.com/kubernetes-sigs/kustomize.git/kustomize}` matches
`kustomize/v5.8.1`.

Some repositories tag every release with a prefix or a date:
`helm-chart-4.12.0`, `router@0.321.2`, `go1.27.4`, `2026_06_11.a9c61ff`. When no
tag matches the default SemVer filter, the version is read out of the tag names
instead. The prefix must be a name without digits, and the version at least
`major.minor`, so snapshot tags such as `weekly.2010-12-15.1` are not mistaken
for versions. A prefixed tag's setter takes the bare version, `4.12.0`. A dated
tag's takes the tag itself, since that is what is checked out, while `?semver/*`
read it as `2026.6.11`. An explicit filter turns this off.

A setter can also take one part of the version, or the commit, as the setter
forms above list. A build from source pins the tag and its commit in one value,
so it checks out the commit the review saw, never what the tag names later:

```yaml
GITHUB_COM_EXAMPLE_TOOL_GIT: v0.1.0-alpha.33@sha1:18598907d4315be915a0c446fdd8aa9b47ba2c22 # kpt-set: ${https://github.com/example/tool.git}@sha1:${https://github.com/example/tool.git?ref/hash/string}
```

The hash of an annotated tag is the commit it points to, not the tag object.

## Transformer

A setter that no `Transformer` names gets the defaults above. A `Transformer`
changes them for one repository. Named after the repository's URL, it serves
every setter that names that URL, and `spec.gitRepository.url` defaults to its
name:

```yaml
apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: https://github.com/kubernetes/kubernetes.git
spec:
  policy:
    semver:
      constraints: ">= 1.32.0, < 1.37.99"
```

Its [CRD](api/v1alpha1/git.git.khres.dev_transformers.yaml), generated from the
Go types, gives its fields. The filter, policy and target fields every pin
transformer shares are listed once, in
[the KRM library](../../kubernetes-sigs/kustomize#fields-every-transformer-shares):

<!-- BEGIN fields -->

<details><summary>9 fields</summary>

| Field                         | Type                                              | Description                                                                                                                                                                                                                                                                                                                                                                           |
| :---------------------------- | :------------------------------------------------ | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `spec.filter`                 | object                                            | Filter limits which references are candidates, by regular expression or exact match. The default is a SemVer regular expression with named groups for each component.                                                                                                                                                                                                                 |
| `spec.gitRepository`          | object                                            | GitRepository is the repository to read versions from.                                                                                                                                                                                                                                                                                                                                |
| `spec.gitRepository.ref`      | object                                            | Ref selects the kind of reference to track and, optionally, a fixed name.                                                                                                                                                                                                                                                                                                             |
| `spec.gitRepository.ref.name` | string                                            | Name is the branch name, tag name or commit hash to pin to, whatever the filter and policy. If empty, the policy chooses the version.                                                                                                                                                                                                                                                 |
| `spec.gitRepository.ref.type` | `branch`, `commit` or `tag`                       | Type is the kind of reference to track: branch, commit or tag. The default is tag.                                                                                                                                                                                                                                                                                                    |
| `spec.gitRepository.url`      | string matching `^(https?\|git\|ssh\|file)://.*$` | URL is the repository address, using the http, https, git, ssh or file scheme. The default is the name of the Transformer.                                                                                                                                                                                                                                                            |
| `spec.mutableTags`            | boolean                                           | MutableTags lets a pinned tag name another commit than the one pinned, for a tag its publisher moves on purpose. Without it, a tag that names another commit than when it was pinned fails the run, since it no longer names what was reviewed; a new tag is an update as usual. A pin that holds only the commit fails when no tag naming a full version names that commit any more. |
| `spec.paths`                  | list of strings                                   | Paths lists the YAML fields to set to the selected version, in KRM path format, e.g. "spec.template.spec.containers[name=app].image".                                                                                                                                                                                                                                                 |
| `spec.policy`                 | object                                            | Policy chooses the winning version among the candidates. The default is SemVer with the constraints "\*".                                                                                                                                                                                                                                                                             |

</details>

<!-- END fields -->

A second policy for the same repository is named by its URL with a qualifier,
such as `?next`, and names the repository in `spec.gitRepository.url`, in place
of the name's default. It gives its policy only to the setters that name it, as
`${https://github.com/example/tool.git?next}` or
`${https://github.com/example/tool.git?next?semver/minor}` do, in any file,
inside its targets or not: a setter binds to the longest Transformer name it
starts with. So one that admits betas leaves the other pins on its repository
alone: `tool.git?next` tracks the newest release, betas included, while the
other pins stay on the newest stable one.

Any field can be left out, and a pinned `ref.name` skips the filter and policy.
Beyond its schema, a Transformer is checked with rules the schema cannot
express, such as one policy at most.

## Library

<!-- BEGIN library -->

| Package                                    | What it does                                                                                                                                                   | Plain Go |
| :----------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/credentials`](pkg/credentials)       | Reads logins to Git servers in the form of git's own credential store, and asks a repository whether it wants the one it has, before anything else is given it | yes      |
| [`pkg/repository/url`](pkg/repository/url) | Normalizes the repository URLs the KRM function libraries key their registries and caches by, and hides their passwords for logging                            | yes      |
| [`pkg/transform`](pkg/transform)           | Resolves the version a Git transformer pins, and caps the versions of a transformer with a gitRef at the Git tag it names                                      | yes      |

<details><summary>go get modules/git/git</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/git/git@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                                     | What it does                                                                  |
| :---------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------- |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/git/git changes --source=.` | runs the KRM function on the workspace, and asks before applying its changes  |
| `dagger call kustomize function --name=github.com/khrisrichardson/khres/modules/git/git digest`             | prints the digest of the function's image, which its reproducible build fixes |
| [`dagger call git-validate --help`](cmd/validate)                                                           | lists the functions of `git-validate`                                         |
| [`dagger check git-validate/conflict-markers`](cmd/validate/main.go#L43)                                    | fails when a file holds a conflict marker Git left                            |
| [`dagger check git-validate/executables`](cmd/validate/main.go#L99)                                         | fails when the workspace holds an executable binary                           |
| [`dagger check git-validate/planted`](cmd/validate/planted.go#L43)                                          | fails when a check of this module misses a planted problem                    |

<!-- END running -->

**With your own kustomize,** which needs a container runtime only for the
container function, any repository can run the function. The Transformer
resource, saved as `transformer.yaml`, is the function's config, and
`./transform` is the binary `go build ./cmd/transform` writes:

```yaml
apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: https://github.com/org/my-app.git
  annotations:
    config.kubernetes.io/function: |
      exec:
        path: ./transform
spec:
  paths:
  - data.version
```

```bash
# Rewrites the setters and fields in the files themselves
kustomize fn run --enable-exec --fn-path transformer.yaml .

# Or as a transformer in kustomization.yaml (transformers: [transformer.yaml])
kustomize build --enable-alpha-plugins --enable-exec .
```

`kustomize fn run` is the one to use: it writes each pin into the files, so a
change reaches review and the commit that renders it. `kustomize build` resolves
at render time instead, so two builds of one commit can render different
versions, and every build needs the network: it suits trying the function, not a
deploy pipeline. It also drops YAML comments when it loads resources, so setters
do not reach the function there; use `paths` and `targets` with it instead.

**As a container function,** from the function's image. The function is pure Go:
it lists references and authenticates with go-git, and runs no `git` or `ssh`.
[`examples/package`](examples/package) uses it: a `ConfigMap` that pins Talos at
`v1.0.0`, and the Transformer beside it, which `kustomize fn run` finds by its
annotation and runs over the package. It rewrites the `ConfigMap`'s
`data.version` in place to Talos's newest tag:

```bash
kustomize fn run --network git/git/examples/package
```

The workspace's own pin updates leave the example alone, by the `examples/` line
in [`.krmignore`](../../../.krmignore), so its stale pin stays for the function
to change. Its Transformer names the image by digest, and gives it the network,
since the function lists the repository's tags:

```yaml
metadata:
  annotations:
    config.kubernetes.io/function: |
      container:
        image: ghcr.io/khrisrichardson/khres-git-git@sha256:…
        network: true
```

The image is published to ghcr.io, signed keyless as its workflow, so the
example needs nothing built. To check that the published image is the one this
source builds, compare the digest the source builds with the example's.

The function authenticates through [`internal/auth`](internal/auth), with the
first credential it finds of the kind the repository's address takes:

| Address                      | Credentials, in order                                                                         |
| :--------------------------- | :-------------------------------------------------------------------------------------------- |
| `https://github.com/…`       | `GH_TOKEN`, `GITHUB_TOKEN` or the stored login of `gh`, as go-gh reads them; then `GIT_TOKEN` |
| `https://gitlab.com/…`       | `GITLAB_TOKEN`, then `GIT_TOKEN`, then the token of a logged-in `glab`                        |
| `ssh://…` or `git@host:path` | the SSH agent, then a key in `~/.ssh`                                                         |
| any other                    | none, which is enough for a public repository                                                 |

A host matches only exactly, so no token reaches another host whose name
contains one of these. A container function sees only the environment variables
its function config passes in, through `envs`.
