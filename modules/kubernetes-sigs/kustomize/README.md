<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# kubernetes-sigs/kustomize

<!-- BEGIN modules -->

| Module                | Path                             | What it is                                                                                                                                     |
| :-------------------- | :------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------- |
| `kustomize`           | [`cmd/kustomize`](cmd/kustomize) | A Dagger module for kustomize, from the Wolfi package pinned in pinned.go, with one method per subcommand                                      |
| `kustomize-transform` | [`cmd/transform`](cmd/transform) | A Dagger module of the generators that lay out YAML as kyaml writes it, and pin each KRM function's example package                            |
| `kustomize-validate`  | [`cmd/validate`](cmd/validate)   | A Dagger module that checks the workspace's kustomizations build, and that the KRM function images the repository publishes build reproducibly |

<!-- END modules -->

Beyond its subcommands, `kustomize` finds and builds the workspace's
kustomizations (`kustomizations`, `build-kustomization`) and finds every KRM
function of the workspace (`functions`, `function`). Each function it returns
builds, runs over a directory, or packages as a container image, with an SBOM, a
CBOM and an optional signature.

```bash
dagger call kustomize version stdout
dagger generate --generator=kustomize-transform/yaml -y
```

## Formatting YAML

`kustomize-transform/yaml` lays out every hand-written YAML file as kyaml writes
it, the style of kubectl and kustomize, and `kustomize-transform/markdown` the
YAML blocks of every hand-written Markdown file. Both change the layout alone:
they keep comments and the order of keys, and fail, naming the file, where kyaml
would change the data, lose a comment, or never settle on a layout.

```bash
dagger generate --generator=kustomize-transform/yaml -y
dagger generate --generator=kustomize-transform/markdown -y
```

A generator that finds nothing to lay out could not run, and its stale check
fails, since its search may be broken. In a workspace with no YAML, or none in
its Markdown, leave that generator out. A change that removes the last such file
leaves it out too:

```toml
[modules.kustomize-transform]
generate.skip = ["markdown"]
```

Several formatters can lay out one Markdown file: this one its YAML, another its
prose. [`reconcile`](../../khrisrichardson/khres/cmd/reconcile) runs each on
what the last wrote. A plain `dagger generate` runs them at once, and when two
of them change one file, it refuses with `conflict between changesets` and
writes nothing. There, run them one at a time, each with its own `--generator`.

## Pin transformers

The KRM functions are found, not listed. In
[`pkg/krm/function`](pkg/krm/function), a KRM function is a main package, not a
Dagger module, that imports kyaml's function framework, directly or through the
workspace's own packages, wherever it lies, and its name is its Go module's
path. One that imports a package of its own module that embeds a
CustomResourceDefinition, in that package's directory or below it, serves that
config API, its Transformer API. A pin transformer embeds its own in `api`,
above the package of its types, `api/v1alpha1`, which the file is written from,
so a program that only uses the types is not built from it.
[`krm.LoadConfig`](pkg/krm) checks each explicit Transformer against it. A pin
transformer is a KRM function that pins a setter of the workspace, as it answers
`--claims`; the formatter in [`cmd/transform`](cmd/transform) answers none, so
it pins nothing. Adding one is adding a function; no module or generator
changes. Each pin transformer's tests hold it to the contract every pin
transformer shares, through [`transformtest`](pkg/transform/transformtest): its
Transformer API with `API`, and its KRM function against a source the test
serves with `Kind`.

```bash
dagger call kustomize functions --source=. name # in the order they run
git=github.com/khrisrichardson/khres/modules/git/git
dagger call kustomize function --name=$git changes --source=path/to/package
dagger call kustomize function --name=$git publish \
	--address=ttl.sh/khres-git-git:1h
dagger call kustomize publish-all --registry=ttl.sh --tag=1h
dagger generate --generator=kustomize-transform/examples -y
```

`changes` also takes `--ssh-private-key`, `--docker-config`, `--npm-token` and
`--github-token`, for the transformers that read private remotes, registries,
packages or GitHub. `dagger call kustomize function --name=<module path> --help`
lists the other methods of a function, which build, run, scan and describe its
image; each that builds the image takes an optional `--runtime` in place of the
one the function declares. Each image is named `khres-<org>-<project>`, such as
`khres-git-git` or `khres-google-go-containerregistry`. `publish-all` pushes
every KRM function as `<registry>/khres-<org>-<project>:<tag>`. A release tag,
such as `v0.2.0`, is written once and last: every image is first published,
signed and attested under its `--version`, and the release tag is written only
when all of them have been, so a failed release leaves no release tag behind.
The `ttl.sh` lines above push your own copy without a registry account; the
build is reproducible, so the digest is the same as anyone else's.

The run order comes from the `replace` directives in each transformer's
`go.mod`: a transformer runs after every other transformer its module replaces
with a local directory, and otherwise by name. A transformer that caps its
versions at a `gitRef` imports `git/git` to resolve it, so `git/git` runs before
it and writes the Git tags it caps at. One that depends on no other transformer
is placed by its name alone. A run over all of them goes in this order, each
over the output of the one before.

<!-- BEGIN order -->

```mermaid
flowchart LR
    ws[("workspace")]
    ws --> coderabbitai_coderabbit
    ws --> git_git
    subgraph pins["the pin transformers, in order"]
        direction LR
        coderabbitai_coderabbit["coderabbitai/coderabbit<br/>the CodeRabbit CLI's release archives"]
        git_git["git/git<br/>Git tags and branches"]
        alpinelinux_apk_tools["alpinelinux/apk-tools<br/>Alpine and Wolfi packages"]
        cli_cli["cli/cli<br/>GitHub release assets"]
        google_go_containerregistry["google/go-containerregistry<br/>image tags and digests"]
        npm_cli["npm/cli<br/>npm packages"]
        git_git --> alpinelinux_apk_tools
        git_git --> cli_cli
        git_git --> google_go_containerregistry
        git_git --> npm_cli
    end
    coderabbitai_coderabbit --> cs
    alpinelinux_apk_tools --> cs
    cli_cli --> cs
    google_go_containerregistry --> cs
    npm_cli --> cs
    cs["one diff"] -->|dagger generate| ws
```

<!-- END order -->

Each step builds its KRM function from the workspace and runs it; one that finds
no setter it handles changes nothing.

`kustomize-transform/examples` pins each transformer's example package, such as
[`git/git`'s](../../git/git/examples/package), to the digest its source builds.
Its stale check, `kustomize-transform/examples/stale`, fails when the source has
changed the image.

## The KRM library

The pin transformers are built on the Go packages in [`pkg`](pkg):

<!-- BEGIN library -->

| Package                                                      | What it does                                                                                                                                                                                                                                                                                          | Plain Go |
| :----------------------------------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/krm`](pkg/krm)                                         | Runs a transformer as a KRM function or over a package directory, and loads, indexes and selects the resources it reads                                                                                                                                                                               | yes      |
| [`pkg/krm/document`](pkg/krm/document)                       | Finds the KRM documents of one apiVersion and kind, wherever the workspace keeps them, and owns the parts of one that a generator may claim: a field of the documents of that apiVersion and kind                                                                                                     | no       |
| [`pkg/krm/fetch`](pkg/krm/fetch)                             | Collects concurrently what KRM functions read                                                                                                                                                                                                                                                         | yes      |
| [`pkg/krm/function`](pkg/krm/function)                       | Finds the KRM functions of a source, and the config API each serves, from what Go and their CustomResourceDefinitions declare, each by its Go module's path, and names what finding them reads, so a check or generator that runs them declares the reads it rests on rather than repeating them      | no       |
| [`pkg/kustomization`](pkg/kustomization)                     | Reads what a kustomization names of other files and directories, as kustomize reads it, so whatever follows a kustomization's references, a check or a transformer, finds the same ones                                                                                                               | yes      |
| [`pkg/transform`](pkg/transform)                             | Resolves the version a transformer pins and writes it through setters and field paths, finding setters only on an allowlist of hosts                                                                                                                                                                  | yes      |
| [`pkg/transform/transformtest`](pkg/transform/transformtest) | Checks that a pin transformer holds to the contract every pin transformer shares, as httptest serves what an HTTP test needs: a transformer's own tests call API with its Transformer API and Kind with a source it serves, so the contract is written once and each transformer is held to all of it | yes      |
| [`pkg/version`](pkg/version)                                 | Holds the filter and policy API every Transformer shares, with its defaults and validation, and the status of the version it selects                                                                                                                                                                  | yes      |
| [`pkg/version/policy`](pkg/version/policy)                   | Selects one version from a list of candidates, in SemVer, numerical or alphabetical order                                                                                                                                                                                                             | yes      |
| [`pkg/yaml/layout`](pkg/yaml/layout)                         | Formats YAML as kyaml writes it, and changes its layout alone                                                                                                                                                                                                                                         | yes      |

<details><summary>go get modules/kubernetes-sigs/kustomize</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>pkg/krm/document</summary>

Package document finds the KRM documents of one apiVersion and kind, wherever
the workspace keeps them, and owns the parts of one that a generator may claim:
a field of the documents of that apiVersion and kind. It registers them with the
engine's part registry, so the engine knows nothing of apiVersion or kind.

</details>

<details><summary>pkg/kustomization</summary>

Package kustomization reads what a kustomization names of other files and
directories, as kustomize reads it, so whatever follows a kustomization's
references, a check or a transformer, finds the same ones. It registers
References with the engine's discovery, so a Files that reads it reads what the
workspace's kustomizations build from, and BuiltElsewhere, the kustomizations
another tool builds, which kustomize-validate's setting in dagger.toml names.

It rests on the engine's discovery and tree packages, and its reader of
dagger.toml, and reads a tree.Tree, with no Dagger in it.

</details>

<details><summary>pkg/version/policy</summary>

Package policy selects one version from a list of candidates, in SemVer,
numerical or alphabetical order.

The three orders and their names are Flux's image policies, as
image-reflector-controller's internal/policy defines them; the code is this
repository's own, generic over what a candidate carries.

</details>

<details><summary>pkg/yaml/layout</summary>

Package layout formats YAML as kyaml writes it, and changes its layout alone.

Format's style is the one kubectl and kustomize write: two spaces deep, with a
sequence at its parent key's indentation. It keeps every comment and every key's
order, and refuses a rewrite that would change the data or lose a comment.

It rests on kyaml and go.yaml.in/yaml, with no Dagger in it.

</details>

<!-- END library -->

### How a run works

Every pin transformer runs the same way, through [`krm`](pkg/krm) and
[`transform`](pkg/transform), and differs only in its source: what it lists
versions from, and how it reads them. Its `main` has two entry points, which
meet in the same processor. With a directory argument, as this module runs it,
it reads and rewrites that package in place. Without one, as kustomize runs it,
it reads a ResourceList on stdin, takes its Transformer from the
`functionConfig`, and writes the result to stdout. Run with `--claims`, it reads
setters on stdin, one a line, and writes those it pins, which is how the pins
table names each setter's transformer.

```mermaid
flowchart TD
    dir["package directory<br/>(Dagger)"] --> items
    stdin["ResourceList on stdin<br/>(kustomize)"] --> items
    items["resources, plus the functionConfig"] --> load
    load["load each Transformer:<br/>schema, Default, Validate"] -->|invalid| err["error result;<br/>skip it"]
    load --> engines
    items --> discover["discover kpt-set setters<br/>on allowed hosts"]
    discover --> engines["one engine per source;<br/>a setter that names a Transformer<br/>is that Transformer's"]
    engines --> fetch["list each source's versions,<br/>concurrently"]
    fetch --> pick["filter, then policy"]
    pick --> write["write setters and spec.paths<br/>into the targeted resources"]
    write --> out["rewritten files, or a<br/>ResourceList on stdout"]
    write --> results["results: updated, newer<br/>version available, errors"]
```

Each transformer's README says what its source is and how it picks from it.

A tag pinned with its commit, `${<url>}@sha1:${<url>?ref/hash/string}`, or an
image pinned by tag and digest, keeps what it named when it was pinned. When the
tag names something else later, the run fails and names both, since the tag no
longer names what was reviewed. A Transformer of `git/git`, `cli/cli` or
`google/go-containerregistry` with `mutableTags: true` follows a tag its
publisher moves on purpose, as a `git/git` Transformer that tracks a branch
follows its head.

A pin moves only to a release published by the release-age floor's cutoff, an
RFC 3339 time in `KHRES_RELEASED_BEFORE`, which `transform/pins` sets. The
engine walks the candidates in the order its pick ranks them and takes the first
published by then, asking each source's publication time only of the candidates
it reaches: an APK's build time, a GitHub release's or a crate's publication
time, an npm version's time, an image's created time, a Git tag's or commit's
time. A target already pinned at a newer version keeps it, and a source with
nothing old enough keeps every pin and reports it held. A version whose source
records no time waits, since nothing says how new it is, and the report says so:
its pin moves to the newest older version with a time before the cutoff, or is
held. An image dated before 2013, when there were none, has no time: a
reproducible build writes a fixed date, such as 1980-01-01. A tag its publisher
moves on purpose never waits, as it keeps no older build to wait on.

A source with versions whose publisher withdrew every one, as npm deprecates and
crates.io yanks, keeps its pins too. The run reports them as
`held-all-withdrawn`, with the publisher's message when it gave one. A source
that cannot be read, or whose filter and policy select no version, fails the
run.

A pin of a Wolfi or Alpine package, an npm package or a crate may move past the
floor to fix a vulnerability. When osv.dev knows a vulnerability of the floor's
pick that the newest release does not have, the pin moves to the oldest younger
release that has none the newest does not, and the run reports it. Only osv.dev
says so: a release whose own notes call it a security fix waits as any other. A
vulnerability the newest release still has is one no move clears, so it neither
starts a move nor stops one.

`KHRES_UPDATE_RULES` holds a workspace's rules for the sources that no
Transformer configures, a JSON object that maps a setter to what its pins may
move to:

```json
{"https://github.com/example/tool.git": {"allowedVersions": "< 2.0.0"}}
```

`allowedVersions` is a SemVer range, or `*` for the source's own default,
`preReleases` admits those, and `releasedBefore` is a cutoff for that source
alone. `held` keeps its pins where they are. The run reports a pin that a rule
holds from a newer version as `held-policy`, and names that version. A source
with no rule keeps its default. A run fails on a range for a Wolfi or Alpine
package, whose versions are not SemVer, and on a rule for a setter that names a
Transformer. `transform/pins` writes the rules from the workspace's
`update-policy.yaml`.

### Fields every Transformer shares

Every pin transformer's `spec` has these fields, from [`version`](pkg/version)
and [`krm`](pkg/krm). Each transformer's README lists the rest of its fields,
and its own defaults for `filter` and `policy`.

<!-- BEGIN sharedfields -->

<details><summary>21 sharedfields</summary>

| Field                               | Type             | Description                                                                                                                                                                 |
| :---------------------------------- | :--------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `spec.filter.equals`                | object           | Equals keeps the candidates whose name is exactly its value.                                                                                                                |
| `spec.filter.equals.value`          | string, required | Value is the one name kept.                                                                                                                                                 |
| `spec.filter.regexp`                | object           | RegExp keeps the candidates whose name matches its expression.                                                                                                              |
| `spec.filter.regexp.expr`           | string, required | Expr is a Go regular expression. A SemVer policy builds the version from its named groups major, minor, patch, prerelease and buildmetadata, or as its template names them. |
| `spec.policy.alphabetical`          | object           | Alphabetical orders the candidates by name.                                                                                                                                 |
| `spec.policy.alphabetical.order`    | `ASC` or `DESC`  | Order is ASC or DESC; the default is DESC, the highest first.                                                                                                               |
| `spec.policy.numerical`             | object           | Numerical orders the candidates by numeric value.                                                                                                                           |
| `spec.policy.numerical.order`       | `ASC` or `DESC`  | Order is ASC or DESC; the default is DESC, the highest first.                                                                                                               |
| `spec.policy.semver`                | object           | SemVer orders the candidates by semantic version.                                                                                                                           |
| `spec.policy.semver.constraints`    | string           | Constraints is the version range, e.g. "^1.2.0"; the default is "\*".                                                                                                       |
| `spec.policy.semver.template`       | string           | Template defines how to assemble the SemVer string from regex capture groups. Example: "{{.major}}.{{.minor}}.{{.patch}}"                                                   |
| `spec.targets`                      | list of objects  | Targets selects the resources to update, by group/version/kind, name, namespace, labels or annotations. If empty, every resource is targeted.                               |
| `spec.targets[].annotationSelector` | string           | AnnotationSelector selects resources by annotations.                                                                                                                        |
| `spec.targets[].gvk`                | object           | Gvk selects resources by Group, Version, and Kind.                                                                                                                          |
| `spec.targets[].gvk.group`          | string           | Group is the API group; empty for the core group.                                                                                                                           |
| `spec.targets[].gvk.kind`           | string           | Kind is the resource kind.                                                                                                                                                  |
| `spec.targets[].gvk.version`        | string           | Version is the API version.                                                                                                                                                 |
| `spec.targets[].labelSelector`      | string           | LabelSelector selects resources by labels (standard K8s requirement syntax).                                                                                                |
| `spec.targets[].name`               | string           | Name selects resources by metadata.name.                                                                                                                                    |
| `spec.targets[].namespace`          | string           | Namespace selects resources by metadata.namespace.                                                                                                                          |
| `spec.targets[].path`               | string           | Path selects resources by their source file path (config.kubernetes.io/path).                                                                                               |

</details>

<!-- END sharedfields -->

## Minimal images

A function image holds only what its function runs. Every function runs on
`kustomize`'s `static-runtime`, for a function that is a static Go binary: CA
certificates from the pinned [Wolfi image](../../wolfi-dev/os), a `/tmp`, and
`HOME` and `PATH`, with no shell and no package manager. No function needs more,
since each computes in Go where a library can: `alpinelinux/apk-tools` reads APK
indexes with apko, and `cli/cli` reads GitHub's API with
[`pkg/releases`](../../cli/cli/pkg/releases) rather than gh. An SSH key is
mounted with its mode set, with no command run, so it works without a shell.

## Building every kustomization

`kustomize-validate/roots/build` builds every kustomization in the workspace,
through each one no other builds on, so none is left that nothing builds. It
finds them; no list names them.

A KRM function the build would run from one of this repository's images runs
from its source instead, as an executable with the Wolfi packages its image has.
So a kustomization that runs one is built with the function as it is in the
tree, with no container runtime and no published image. The pin transformers are
meant to rewrite files rather than run in a build, as
[`git/git`](../../git/git#running-it) explains, so this workspace has no such
kustomization of its own: this is for a repository that has one.

A Talos fleet, which kustomize alone does not build, is the exception: its
documents are not Kubernetes resources, so each of its nodes is built by
rendering it. The `builtElsewhere` setting in `dagger.toml` names what to leave
out, and `talos-transform/built-elsewhere` writes it from the fleets it finds:

```toml
[modules.kustomize-validate.settings]
builtElsewhere = ["fleets/a"]
```

Each check prints which root kustomizations the setting leaves out, and fails
for a directory that holds none. Without the setting, a workspace with a fleet
fails at the fleet's nodes. A kustomization inside a fleet that no node builds
on would be built by nothing, so `talos-validate/fleets/config` fails for it.

## Reproducible images

`kustomize-validate/functions/reproducible` builds each function image from
scratch, sharing no cached result with Dagger or with Go's build cache, and
fails unless its binary is byte for byte the one the ordinary, possibly cached,
build gives and the two images have the same digest. The binary's mtime and the
image's creation time are fixed at `sourceDateEpoch`, so a published image can
be rebuilt from source and compared with the one that was signed. Each function
is a check of its own, keyed by its Go module's directory, and holds only what
that function is built from, so a change to one function builds no other again.

An image is compared, pinned and pushed in a canonical form, which
[go-containerregistry](https://github.com/google/go-containerregistry) writes
from the files of its layers and its configuration alone: each layer compressed
again with gzip, and no history. The image Dagger exports names each layer in
its history by the description the engine's cache holds for it, which changes
with the cache: a layer built in the run is named by its operation, and one the
engine found on disk as it started is a "rehydrated persisted snapshot".

That check compares two builds on one engine. A release compares two machines
too: `kustomize image-references` returns each image's name and digest and
pushes nothing, and `publish-all`, given them as `expected`, pushes nothing
unless its own build gives the same.

## Signed images and provenance

`kustomize function --name=<module path>` returns a KRM function of the
workspace. Each one returned has these methods:

- `container` builds its KRM container function image.
- `notices` returns what the licenses of the libraries in the function's binary
  ask to be passed on with it, which [go-licenses](../../google/go-licenses)
  collects: each library's license and its `NOTICE` file, and its source where
  its license asks for that. The image holds them in `/licenses`, so whoever
  passes the image on passes them on too. Building the image fails when a
  library's license can't be named.
- `sbom` returns an SPDX bill of materials of that image, from
  [syft](../../anchore/syft).
- `cbom` returns a CycloneDX cryptography bill of materials. It lists the
  algorithms and protocols the function's binary can run, each linked to the Go
  module that provides it, which the [CBOM library](../../golang/go/pkg/cbom)
  reads from the binary's symbols. It also lists the certificates of the image's
  CA bundle, with their keys and algorithms, which
  [cbomkit-theia](../../cbomkit/cbomkit-theia) adds.
- `publish` pushes the image and returns its reference by digest.
  `--registry-username` with `--registry-password` authenticate the push;
  without them it pushes anonymously.

A function built from the workspace holds no version control, so syft and Go
give the workspace's own modules no version. `sbom`, `cbom` and `publish` take
`--version`, a Go module version such as the commit's pseudo-version, and name
those modules at it; [`publish.yaml`](../../../.github/workflows/publish.yaml)
passes one.

Given a [cosign](../../sigstore/cosign) key, or an OIDC identity token for
keyless signing, `publish` also signs the digest and attaches three signed
attestations: the SBOM, the CBOM, and an OpenVEX document from
[govulncheck's `openvex`](../../golang/vuln#openvex). The VEX says which known
vulnerabilities of the modules the SBOM lists the function never calls
(`not_affected`, `vulnerable_code_not_in_execute_path`), so a consumer's
scanner, such as grype with `--vex`, can skip them. Each statement names the
image, as a `pkg:oci` purl by digest, and the image's repository is the author.
`publish-all` takes the same signing flags:

```bash
dagger call kustomize function --name=git/git \
	publish --address=ttl.sh/khres-git-git:1h \
	--signing-key=file://cosign.key --signing-password=env://COSIGN_PASSWORD
```

The signature is made with the key alone, so nothing is recorded in Sigstore's
public transparency log. [cosign](../../sigstore/cosign) shows how to verify the
signature with the public key. Each attestation is verified the same way, by its
type:

```bash
dagger call cosign --source=. verify-attestation with-exec \
	--args=--key,cosign.pub,--insecure-ignore-tlog,--type,spdxjson,"$REF" \
	stdout
dagger call cosign --source=. verify-attestation with-exec \
	--args=--key,cosign.pub,--insecure-ignore-tlog,--type,cyclonedx,"$REF" \
	stdout
dagger call cosign --source=. verify-attestation with-exec \
	--args=--key,cosign.pub,--insecure-ignore-tlog,--type,openvex,"$REF" \
	stdout
```

A keyless signature, as a CI job makes with GitHub's OIDC token, is recorded in
Sigstore's public log with the certificate Fulcio issued for the workflow, and
is verified by that identity instead of a key. A reusable workflow that
publishes gives the identity of that workflow, whichever workflow calls it. For
an image `REF` published from the repository `$OWNER/$REPO`:

```bash
args=--certificate-oidc-issuer,https://token.actions.githubusercontent.com
args=$args,--certificate-identity,https://github.com/$OWNER/$REPO/.github/workflows/publish.yaml@refs/heads/main
dagger call cosign verify with-exec --args="$args,$REF" stdout
```

## Running it

<!-- BEGIN running -->

| Command                                                                                                | What it does                                                         |
| :----------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------- |
| [`dagger call kustomize --help`](cmd/kustomize)                                                        | lists the functions of `kustomize`                                   |
| [`dagger call kustomize-transform --help`](cmd/transform/.dagger)                                      | lists the functions of `kustomize-transform`                         |
| [`dagger call kustomize-validate --help`](cmd/validate)                                                | lists the functions of `kustomize-validate`                          |
| `dagger check kustomize-validate/basePatches`                                                          | fails when a base's patch changes no build that reaches it           |
| [`dagger check kustomize-validate/functions/reproducible`](cmd/validate/main.go#L117)                  | fails when the function's image does not build reproducibly          |
| [`dagger check kustomize-validate/planted`](cmd/validate/planted.go#L71)                               | fails when a check of this module misses a planted problem           |
| [`dagger generate --generator=kustomize-transform/examples -y`](cmd/transform/.dagger/examples.go#L55) | pins each KRM function's example package to its built digest         |
| [`dagger generate --generator=kustomize-transform/markdown -y`](cmd/transform/.dagger/yaml.go#L71)     | lays out the YAML blocks of every hand-written Markdown file         |
| [`dagger generate --generator=kustomize-transform/yaml -y`](cmd/transform/.dagger/yaml.go#L40)         | lays out every hand-written YAML file as kyaml writes it             |
| [`dagger generate --generator=kustomize/bindings -y`](cmd/kustomize/bindings.go#L32)                   | regenerates commands.gen.go from the pinned kustomize                |
| `dagger generate --generator=kustomize/wolfi-lock -y`                                                  | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins, |

| Package                   | Pinned by               | Verified by                                    | Value      |
| :------------------------ | :---------------------- | :--------------------------------------------- | :--------- |
| `pkg:apk/wolfi/kustomize` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `5.8.3-r4` |

<!-- END running -->
