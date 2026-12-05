# kubernetes-sigs/kustomize

## The KRM library

The pin transformers are built on the Go packages in [`pkg`](pkg):

| Package                                        | What it does                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| :--------------------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`krm`](pkg/krm)                               | Runs a transformer as a KRM function (`Main`, `ExecuteFunction`) or over a package directory (`ExecuteStandardPipeline`, which refuses a package that contains a symlink and writes back only what a transformer changed: a changed value in place in the file's own text, so a pin update changes only the pinned value, and a file with no change not at all). Also loads and validates Transformer resources (`LoadConfig`), and indexes and selects resources |
| [`transform`](pkg/transform)                   | `BaseEngine`, which resolves a version and writes it through setters and field paths; setter discovery, restricted to an allowlist of hosts                                                                                                                                                                                                                                                                                                                       |
| [`transformtest`](pkg/transform/transformtest) | Checks that a pin transformer holds to the contract they share: that its Transformer API rejects unknown fields and gives a setter the Transformer an explicit one of its URL would be, and that its KRM function pins, fails when no version can be chosen, and writes nothing when a run fails                                                                                                                                                                  |
| [`version`](pkg/version)                       | The `filter` and `policy` API every Transformer shares, with its defaults and validation, and the SemVer, numerical and alphabetical policies                                                                                                                                                                                                                                                                                                                     |
| [`kustomization`](pkg/kustomization)           | What a kustomization names of other files and directories, as kustomize reads it, so the checks and transformers that follow its references find the same ones                                                                                                                                                                                                                                                                                                    |
| [`core`](pkg/core)                             | Concurrent data collection, HTTP reads that retry with backoff, and URL normalization                                                                                                                                                                                                                                                                                                                                                                             |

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
publisher moves on purpose.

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
| `spec.policy.semver.constraints`    | string           | Constraints is the version range, e.g. "^1.2.0"; the default is "*".                                                                                                        |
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
