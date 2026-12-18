# modules

Every module of the workspace but its own two,
[`transform`](../.dagger/modules/transform), whose generators span every
project, and [`reconcile`](../.dagger/modules/reconcile), which runs them all,
under the upstream project it wraps, such as `golang/go`, `cli/cli` or
`kubernetes-sigs/kustomize`. Inside a project, `cmd/` holds one module per job,
named by the kind of job, as the [README](../README.md#how-it-is-organized) maps
them. Each project's README describes its modules: the tables in it are
generated, and the rest says what a reader would not guess from them.

## Contracts

Each kind of module holds to one contract, so every module of a kind is used the
same way, whether a generator wrote it or a person did. The
[`daggerkind`](golangci/golangci-lint#the-workspaces-linters) linter checks what
the code can show.

| Kind            | Module                                                            | Contract                                          |
| :-------------- | :---------------------------------------------------------------- | :------------------------------------------------ |
| Toolchain       | `<tool>`, in `cmd/<tool>`                                         | [The tool, at a pinned version](#toolchain)       |
| Service         | `<server>`, in `cmd/<server>`                                     | [A server other modules bind](#service)           |
| Check           | `<repo>-validate`, in `cmd/validate`                              | [Fails when the workspace breaks a rule](#check)  |
| Generator       | `<repo>-transform`, in `cmd/transform` or `cmd/transform/.dagger` | [Brings files up to date](#generator)             |
| Writer          | `<repo>-generate`, in `cmd/generate`                              | [Writes code for other modules](#writer)          |
| Pin transformer | none: `api/v1alpha1` and `cmd/transform`                          | [Keeps one kind of pin current](#pin-transformer) |

A kind is named for what Dagger calls its functions, a check or a generator, and
a module for what it does to the workspace: a `-transform` module's generators
bring files up to date, and a `-generate` module writes new code.

### Toolchain

[`dagger-generate`](dagger/dagger) writes a toolchain for a CLI it can install:
from a Wolfi package, a signed GitHub release, a build from source, or an npm
package. Any other toolchain is written by hand, such as one that installs a
crate through [`cargo`](rust-lang/cargo), as [`taplo`](tamasfe/taplo) does.

- It takes its source only through `New(source, path, args)`, each optional and
  in that order, after the context if it takes one.
- It reports the version it pins through `Pinned()`, read by setter from the
  `pins.gen.go` that `dagger-generate/pins` writes from its `env.yaml`.
- Its `Ctr`, the container with the tool as its entrypoint, can be rebuilt
  around another container through `WithCtr`. A tool whose install its own
  generator writes, such as an npm lock, has no `Ctr`, so a stale lock fails
  only the generator that fixes it.
- Its generators write only its own directory: the `<tool>/bindings` generator
  of a Cobra or kingpin CLI, which regenerates its methods from the tool's help,
  and the `<tool>/lock` and `<tool>/overrides` generators of an npm CLI.

### Service

- `Service` takes nothing but a context and returns the server as a
  `*dagger.Service`. What a run needs, such as a client's settings, is passed to
  `New`.
- It listens on every address. `New` takes the name it is bound under as `host`,
  whose default is the module's name, and the main object gives that name as
  `Host` and the address callers reach it at as `URL`, so no caller spells its
  name or its port.
- Its image is pinned by digest in `env.yaml`, with its signer in
  [`policy.yaml`](sigstore/cosign/policy.yaml), or it is built from source at a
  pinned commit.
- It runs with the engine's root capabilities only when its server needs one,
  and the function's doc or a comment in its body says which, and why.

### Check

- A module whose name ends in `-validate` holds checks, functions marked
  `+check`, and no generator.
- Each check's doc comment opens with a one-line summary of when it fails, which
  Dagger shows and the [checks table](#checks) lists.
- A check reads the workspace and writes nothing, and needs no credentials.

### Generator

- A module whose name ends in `-transform` holds generators, functions marked
  `+generate`, and no check.
- Each returns the diff that brings the files it owns up to date, and its doc
  comment opens with a one-line summary of what it writes.
- Its validation is the reconcile: `reconcile reconciled` fails when it, or any
  generator a change reaches, would change a committed file. Dagger's
  `<generator>/stale` check asks the same of it alone.

### Writer

- A module whose name ends in `-generate` writes code for other modules, such as
  a toolchain's bindings, and holds no check.
- Its output is committed, and a generator writes it, `<tool>/bindings` for a
  toolchain's bindings, so the reconcile holds it to date.
- [`dagger-generate`](dagger/dagger) also writes whole toolchain modules and
  `dagger.toml`.

### Pin transformer

- Its `api/v1alpha1` package holds its `Transformer` type, with `GetName`,
  `Default` and `Validate`, and the CRD controller-gen writes from it.
- Its KRM function is `cmd/transform/main.go`, with no Dagger module, and its
  name is its project's, `<org>/<project>`. kustomize finds it by that shape, so
  adding one changes no module or generator.
- A source that is a list of versions gives its kind through
  [`transform.NewListKind`](kubernetes-sigs/kustomize/pkg/transform): `New`, the
  engine of a Transformer, and `Virtual`, the Transformer a setter names, which
  is defaulted and validated as an explicit one is.
- It runs after each pin transformer its `go.mod` replaces with a local
  directory, so `git/git` runs before those that cap their versions at a
  `gitRef`.

The pin transformers, each for one kind of pin, as its Transformer API's package
comment says:

<!-- BEGIN transformers -->

- [`coderabbitai/coderabbit`](coderabbitai/coderabbit): the CodeRabbit CLI's
  release archives
- [`git/git`](git/git): Git tags and branches
- [`alpinelinux/apk-tools`](alpinelinux/apk-tools): Alpine and Wolfi packages
- [`cli/cli`](cli/cli): GitHub release assets
- [`google/go-containerregistry`](google/go-containerregistry): image tags and
  digests
- [`npm/cli`](npm/cli): npm packages
- [`rust-lang/cargo`](rust-lang/cargo): crates

<!-- END transformers -->

Each also runs under kustomize, on any repository, as
[`git/git`](git/git#running-it) shows.

## Pins

Every pinned version lives in an `env.yaml` next to the module that uses it,
with a `# kpt-set` setter naming its source:

```yaml
GITHUB_COM_EXAMPLE_TOOL_GIT: v1.14.1 # kpt-set: ${https://github.com/example/tool.git}
```

The pin transformers and the Dagger modules read setters with one library,
[`kptdev/krm-functions-catalog`](kptdev/krm-functions-catalog), so they agree on
what a value's setters hold.

A tool's configuration stays at the repository root, where the tool looks for
it, and no module passes a path to it: [`.golangci.yml`](../.golangci.yml),
[`.markdownlint-cli2.yaml`](../.markdownlint-cli2.yaml),
[`.prettierrc.yaml`](../.prettierrc.yaml), [`.taplo.toml`](../.taplo.toml),
[`.betterleaks.toml`](../.betterleaks.toml) and
[`.conform.yaml`](../.conform.yaml).

## Writing a service

A service also keeps its secrets and its state to these rules:

- What it needs made, such as keys, certificates and secrets, is made by `New`,
  and kept in neither the image nor the repository.
- A secret is a `*dagger.Secret`, mounted as a secret or set as a secret
  variable, never written as a plain file. A secret the server writes itself,
  such as a service account key, is read where it is used, inside the exec that
  needs it, and never through an exec's output, which logs and traces record.
- It keeps no state between runs. A server whose state must outlive a restart,
  as Dagger starts a service again for each client that binds it, keeps it in
  cache volumes named for that instance, locked so that one instance runs at a
  time. A volume a client mounts while the server runs, such as one the server
  writes a key to, cannot be locked, so its name is random and private to the
  module.

## To add a module

1. Write it in `modules/<owner>/<repo>/cmd/<name>`, with a `dagger-module.toml`
   that names it and a `main.go` that holds to its kind's contract. For a CLI,
   run `dagger call dagger-generate toolchain --repo=<repo> --pkg=<pkg> -y`
   instead, as [`dagger-generate`](dagger/dagger) shows.
2. Pin what it installs or runs in the module's `env.yaml`, with a `# kpt-set`
   setter naming its source. A service's image is pinned by digest, with a rule
   for its signer in [`policy.yaml`](sigstore/cosign/policy.yaml).
3. Run `dagger call reconcile workspace -y`, which writes the rest of a
   toolchain module from its record, records the module and the clients it
   imports in `dagger.toml`, writes its generated code, and runs its own
   generators, such as `<tool>/bindings`.
4. Run `dagger check`.

A tool that only formats or fixes files, such as gofumpt, Prettier, shfmt or
taplo, needs no module beyond its toolchain.

## Checks

<!-- BEGIN checks -->

<details><summary>92 checks</summary>

| Check                                                                                                               | Fails when                                                                      |
| :------------------------------------------------------------------------------------------------------------------ | :------------------------------------------------------------------------------ |
| [`actionlint-validate/workflows`](rhysd/actionlint/cmd/validate/main.go#L38)                                        | actionlint finds a problem in a GitHub Actions workflow                         |
| [`betterleaks-validate/secrets`](betterleaks/betterleaks/cmd/validate/main.go#L35)                                  | betterleaks finds a secret in a file of the workspace                           |
| [`codeql-action-validate/actions`](github/codeql-action/cmd/validate/main.go#L58)                                   | CodeQL finds a flaw in a workflow or a local action                             |
| [`conform-validate/commits`](siderolabs/conform/cmd/validate/main.go#L54)                                           | the commit at HEAD breaks the workspace's .conform.yaml                         |
| [`conventionalcommits-org-validate/commits`](conventional-commits/conventionalcommits.org/cmd/validate/main.go#L67) | HEAD's message breaks the grammar releases read it by                           |
| [`cosign-validate/signatures`](sigstore/cosign/cmd/validate/main.go#L54)                                            | a pin or a node's image is not signed by whom it must be                        |
| [`dagger-validate/conflicts`](dagger/dagger/cmd/validate/conflicts.go#L36)                                          | two generators own the same of a file                                           |
| [`dagger-validate/empty-directories`](dagger/dagger/cmd/validate/main.go#L35)                                       | the workspace has an empty directory                                            |
| [`dagger-validate/frameworks`](dagger/dagger/cmd/validate/frameworks.go#L39)                                        | a toolchain record names a framework its CLI does not use                       |
| [`dagger-validate/module-names`](dagger/dagger/cmd/validate/layout.go#L67)                                          | a module is not named for its directory                                         |
| [`dagger-validate/project-readmes`](dagger/dagger/cmd/validate/layout.go#L33)                                       | a project under modules has no README                                           |
| [`git-validate/conflict-markers`](git/git/cmd/validate/main.go#L36)                                                 | a file holds a conflict marker Git left                                         |
| [`go-validate/modules/test`](golang/go/cmd/validate/main.go#L81)                                                    | a test fails in the Go module                                                   |
| [`go-validate/replaces`](golang/go/cmd/validate/replaces.go#L30)                                                    | a replace directive in any go.mod has no reason                                 |
| [`golangci-lint-validate/modules/lint`](golangci/golangci-lint/cmd/validate/main.go#L76)                            | golangci-lint reports anything in the Go module                                 |
| [`grype-validate/images`](anchore/grype/cmd/validate/main.go#L42)                                                   | a published KRM function image has a vulnerability with a fix                   |
| [`image-factory-validate/schematic`](siderolabs/image-factory/cmd/validate/main.go#L38)                             | the factory does not start and store a schematic                                |
| [`importvet-validate/imports`](siderolabs/importvet/cmd/validate/main.go#L43)                                       | a package imports a path an .importvet.yaml rule denies                         |
| [`krm-functions-catalog-validate/keys`](kptdev/krm-functions-catalog/cmd/validate/keys.go#L36)                      | a pinned value's key does not mirror its kpt-set setter                         |
| [`krm-functions-catalog-validate/setters`](kptdev/krm-functions-catalog/cmd/validate/setters.go#L37)                | a kpt-set setter names neither its source nor a file                            |
| [`krm-functions-catalog-validate/values`](kptdev/krm-functions-catalog/cmd/validate/values.go#L37)                  | a kpt-set setter writes two values                                              |
| [`kustomize-validate/build`](kubernetes-sigs/kustomize/cmd/validate/main.go#L87)                                    | a kustomization does not build, or nothing builds it                            |
| [`kustomize-validate/reproducible`](kubernetes-sigs/kustomize/cmd/validate/main.go#L40)                             | a KRM function image does not build reproducibly                                |
| [`markdownlint-cli2-validate/lint`](davidanson/markdownlint-cli2/cmd/validate/main.go#L34)                          | markdownlint reports a problem in a Markdown file                               |
| [`markdownlint-cli2-validate/shell-width`](davidanson/markdownlint-cli2/cmd/validate/width.go#L45)                  | a shell block in hand-written Markdown has a line past Prettier's width         |
| [`omni-validate/templates`](siderolabs/omni/cmd/validate/main.go#L38)                                               | an Omni cluster template breaks Omni's rules                                    |
| [`shellcheck-validate/scripts/lint`](koalaman/shellcheck/cmd/validate/main.go#L75)                                  | ShellCheck finds a problem in the script                                        |
| [`talos-validate/boot`](siderolabs/talos/cmd/validate/boot.go#L68)                                                  | an Omni cluster template's cluster does not boot and pass the integration suite |
| [`talos-validate/clusters`](siderolabs/talos/cmd/validate/main.go#L71)                                              | an Omni cluster template's Talos configuration is invalid                       |
| [`talos-validate/fleets`](siderolabs/talos/cmd/validate/main.go#L196)                                               | a node of a Talos fleet has an invalid configuration                            |
| [`talos-validate/next`](siderolabs/talos/cmd/validate/main.go#L394)                                                 | a cluster would not survive the next Talos release                              |
| [`talos-validate/patches`](siderolabs/talos/cmd/validate/main.go#L134)                                              | a Talos config patch is not a single typed document                             |
| [`talos-validate/ports`](siderolabs/talos/cmd/validate/ports.go#L40)                                                | Talos has changed a file a port copies since the release it was compared with   |
| [`talos-validate/releases`](siderolabs/talos/cmd/validate/releases.go#L38)                                          | talosctl or the boot image is not the clusters' newest Talos                    |
| [`tools-validate/unreachable`](golang/tools/cmd/validate/main.go#L53)                                               | deadcode finds a function that nothing reaches                                  |
| [`vuln-validate/binaries`](golang/vuln/cmd/validate/binaries.go#L63)                                                | a pinned prebuilt binary reaches a known, unaccepted vulnerability              |
| [`vuln-validate/crates`](golang/vuln/cmd/validate/crates.go#L62)                                                    | a pinned crate locks a dependency that a later version fixes                    |
| [`vuln-validate/modules/vulnerabilities`](golang/vuln/cmd/validate/main.go#L80)                                     | the module's code reaches a known vulnerability                                 |
| [`vuln-validate/npm`](golang/vuln/cmd/validate/npm.go#L51)                                                          | an npm tool locks a package version that a later version fixes                  |
| [`vuln-validate/packages`](golang/vuln/cmd/validate/packages.go#L43)                                                | a pinned Wolfi package has a vulnerability a later version fixes                |
| `<generator>/stale`                                                                                                 | a generator would change a committed file                                       |

</details>

<!-- END checks -->

## Generators, and the checks they come with

<!-- BEGIN generators -->

<details><summary>52 generators</summary>

| Generator                                                                                         | What it does                                                                                                                       |
| :------------------------------------------------------------------------------------------------ | :--------------------------------------------------------------------------------------------------------------------------------- |
| `actionlint/wolfi-lock`                                                                           | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| `betterleaks/wolfi-lock`                                                                          | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| `buf/wolfi-lock`                                                                                  | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| `cargo/wolfi-lock`                                                                                | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| `codeql/wolfi-lock`                                                                               | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| `coderabbit/wolfi-lock`                                                                           | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| `controller-gen/wolfi-lock`                                                                       | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| `conventionalcommits-org-validate/wolfi-lock`                                                     | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| [`cosign-transform/policy`](sigstore/cosign/cmd/transform/policy.go#L49)                          | drops from policy.yaml every rule that governs nothing                                                                             |
| `cosign/wolfi-lock`                                                                               | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| [`dagger-generate/config`](dagger/dagger/cmd/generate/config.go#L82)                              | records the workspace's modules, and the clients each imports, in dagger.toml                                                      |
| [`dagger-generate/engine`](dagger/dagger/cmd/generate/engine.go#L92)                              | pins every Dagger CLI and engine the workspace names to one release                                                                |
| [`dagger-generate/installs`](dagger/dagger/cmd/generate/installs.go#L78)                          | chooses again how each toolchain module installs its CLI                                                                           |
| [`dagger-generate/modules`](dagger/dagger/cmd/generate/modules.go#L55)                            | writes the go.mod and go.sum of each hand-written module that has none                                                             |
| [`dagger-generate/pins`](dagger/dagger/cmd/generate/pins.go#L61)                                  | writes each module's pins as Go, from its env.yaml                                                                                 |
| [`dagger-generate/toolchains`](dagger/dagger/cmd/generate/toolchains.go#L170)                     | writes each toolchain module from its toolchain.yaml and the current templates                                                     |
| `gofumpt/wolfi-lock`                                                                              | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| `golang/wolfi-lock`                                                                               | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| `golangci-lint/wolfi-lock`                                                                        | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| `govulncheck/wolfi-lock`                                                                          | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| `grype/wolfi-lock`                                                                                | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| [`importvet-transform/rules`](siderolabs/importvet/cmd/transform/rules.go#L74)                    | writes the import rules of the KRM functions and their library                                                                     |
| [`kustomize-transform/examples`](kubernetes-sigs/kustomize/cmd/transform/.dagger/examples.go#L52) | pins each transformer's example package to its built digest                                                                        |
| [`kustomize-transform/format`](kubernetes-sigs/kustomize/cmd/transform/.dagger/main.go#L43)       | lays out kustomization.yaml and resources.yaml files as kustomize does                                                             |
| `kustomize/wolfi-lock`                                                                            | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| [`markdownlint/lock`](davidanson/markdownlint-cli2/cmd/markdownlint/main.go#L119)                 | writes the lockfile for the npm packages env.yaml pins                                                                             |
| [`markdownlint/overrides`](davidanson/markdownlint-cli2/cmd/markdownlint/main.go#L167)            | writes overrides.json, the fix of each vulnerable package version                                                                  |
| `npm/wolfi-lock`                                                                                  | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| [`prettier/lock`](prettier/prettier/cmd/prettier/main.go#L119)                                    | writes the lockfile for the npm packages env.yaml pins                                                                             |
| [`prettier/overrides`](prettier/prettier/cmd/prettier/main.go#L167)                               | writes overrides.json, the fix of each vulnerable package version                                                                  |
| `shfmt/wolfi-lock`                                                                                | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| `syft/wolfi-lock`                                                                                 | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,                                                                |
| [`talos-transform/kubernetes`](siderolabs/talos/cmd/transform/kubernetes.go#L89)                  | caps each Kubernetes Transformer, and the images following it, at what Talos supports                                              |
| [`talos-transform/port`](siderolabs/talos/cmd/transform/port.go#L62)                              | holds each module that ports Talos code at the versions Talos builds with                                                          |
| [`talos-transform/render`](siderolabs/talos/cmd/transform/main.go#L62)                            | writes each node's configuration for every Talos fleet in the workspace                                                            |
| [`talos-transform/schematic`](siderolabs/talos/cmd/transform/schematic.go#L71)                    | writes each Image Factory schematic's ID into its images' setters                                                                  |
| [`vuln-transform/accepted`](golang/vuln/cmd/transform/accepted.go#L46)                            | drops from accepted.yaml what no longer needs accepting                                                                            |
| [`wolfi/lock`](wolfi-dev/os/cmd/wolfi/lock.go#L69)                                                | writes apk.lock.json, the closure of the build base's pinned packages                                                              |
| `<toolchain>/bindings`                                                                            | regenerates a toolchain's `commands.gen.go` from its pinned version, for each module marked (bindings) under [Projects](#projects) |

</details>

<!-- END generators -->

## Projects

<!-- BEGIN projects -->

<details><summary>47 projects</summary>

| Project                                                                                        | Holds                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| :--------------------------------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`alecthomas/kingpin`](alecthomas/kingpin)                                                     | [`kingpin-generate`](alecthomas/kingpin/cmd/generate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| [`alpinelinux/apk-tools`](alpinelinux/apk-tools)                                               | KRM function `alpinelinux/apk-tools`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| [`anchore/grype`](anchore/grype)                                                               | [`grype`](anchore/grype/cmd/grype) (bindings), [`grype-validate`](anchore/grype/cmd/validate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| [`anchore/syft`](anchore/syft)                                                                 | [`syft`](anchore/syft/cmd/syft) (bindings)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| [`betterleaks/betterleaks`](betterleaks/betterleaks)                                           | [`betterleaks`](betterleaks/betterleaks/cmd/betterleaks) (bindings), [`betterleaks-validate`](betterleaks/betterleaks/cmd/validate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| [`bufbuild/buf`](bufbuild/buf)                                                                 | [`buf`](bufbuild/buf/cmd/buf) (bindings)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| [`cbomkit/cbomkit-theia`](cbomkit/cbomkit-theia)                                               | [`cbomkit-theia`](cbomkit/cbomkit-theia/cmd/cbomkit-theia) (bindings)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| [`cli/cli`](cli/cli)                                                                           | KRM function `cli/cli`, [`pkg/releases`](cli/cli/pkg/releases)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| [`coderabbitai/coderabbit`](coderabbitai/coderabbit)                                           | [`coderabbit`](coderabbitai/coderabbit/cmd/coderabbit), KRM function `coderabbitai/coderabbit`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| [`conventional-commits/conventionalcommits.org`](conventional-commits/conventionalcommits.org) | [`conventionalcommits-org-validate`](conventional-commits/conventionalcommits.org/cmd/validate), [`release`](conventional-commits/conventionalcommits.org/cmd/release), [`pkg/release`](conventional-commits/conventionalcommits.org/pkg/release)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| [`dagger/dagger`](dagger/dagger)                                                               | [`dagger-generate`](dagger/dagger/cmd/generate), [`dagger-validate`](dagger/dagger/cmd/validate), [`pkg/certificate`](dagger/dagger/pkg/certificate), [`pkg/cli`](dagger/dagger/pkg/cli), [`pkg/collection`](dagger/dagger/pkg/collection), [`pkg/dagger/name`](dagger/dagger/pkg/dagger/name), [`pkg/dagger/toml`](dagger/dagger/pkg/dagger/toml), [`pkg/declaration`](dagger/dagger/pkg/declaration), [`pkg/discovery`](dagger/dagger/pkg/discovery), [`pkg/discovery/directory`](dagger/dagger/pkg/discovery/directory), [`pkg/ownership`](dagger/dagger/pkg/ownership), [`pkg/ownership/declarations`](dagger/dagger/pkg/ownership/declarations), [`pkg/ownership/hold`](dagger/dagger/pkg/ownership/hold), [`pkg/reconcile`](dagger/dagger/pkg/reconcile), [`pkg/secret`](dagger/dagger/pkg/secret), [`pkg/tree`](dagger/dagger/pkg/tree), [`pkg/tree/directory`](dagger/dagger/pkg/tree/directory), [`pkg/tree/treetest`](dagger/dagger/pkg/tree/treetest), [`pkg/workspace`](dagger/dagger/pkg/workspace) |
| [`davidanson/markdownlint-cli2`](davidanson/markdownlint-cli2)                                 | [`markdownlint`](davidanson/markdownlint-cli2/cmd/markdownlint), [`markdownlint-cli2-validate`](davidanson/markdownlint-cli2/cmd/validate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| [`dexidp/dex`](dexidp/dex)                                                                     | [`dex`](dexidp/dex/cmd/dex)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| [`git/git`](git/git)                                                                           | [`git-validate`](git/git/cmd/validate), KRM function `git/git`, [`pkg/repository/url`](git/git/pkg/repository/url), [`pkg/transform`](git/git/pkg/transform)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| [`github/codeql-action`](github/codeql-action)                                                 | [`codeql`](github/codeql-action/cmd/codeql), [`codeql-action-validate`](github/codeql-action/cmd/validate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| [`golang/go`](golang/go)                                                                       | [`go-validate`](golang/go/cmd/validate), [`golang`](golang/go/cmd/golang) (bindings), [`pkg/cbom`](golang/go/pkg/cbom), [`pkg/directive`](golang/go/pkg/directive), [`pkg/golist`](golang/go/pkg/golist), [`pkg/module`](golang/go/pkg/module)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| [`golang/tools`](golang/tools)                                                                 | [`deadcode`](golang/tools/cmd/deadcode), [`tools-validate`](golang/tools/cmd/validate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| [`golang/vuln`](golang/vuln)                                                                   | [`govulncheck`](golang/vuln/cmd/govulncheck), [`vuln-transform`](golang/vuln/cmd/transform), [`vuln-validate`](golang/vuln/cmd/validate), [`pkg/vulnjson`](golang/vuln/pkg/vulnjson)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| [`golangci/golangci-lint`](golangci/golangci-lint)                                             | [`golangci-lint`](golangci/golangci-lint/cmd/golangci-lint) (bindings), [`golangci-lint-validate`](golangci/golangci-lint/cmd/validate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| [`google/go-containerregistry`](google/go-containerregistry)                                   | KRM function `google/go-containerregistry`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| [`google/osv.dev`](google/osv.dev)                                                             | [`pkg/osv`](google/osv.dev/pkg/osv)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| [`khrisrichardson/khres`](khrisrichardson/khres)                                               | [`pkg/checks/ratchet`](khrisrichardson/khres/pkg/checks/ratchet), [`pkg/checks/stability`](khrisrichardson/khres/pkg/checks/stability), [`pkg/forge`](khrisrichardson/khres/pkg/forge), [`pkg/pins`](khrisrichardson/khres/pkg/pins), [`pkg/reference`](khrisrichardson/khres/pkg/reference)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| [`koalaman/shellcheck`](koalaman/shellcheck)                                                   | [`shellcheck`](koalaman/shellcheck/cmd/shellcheck), [`shellcheck-validate`](koalaman/shellcheck/cmd/validate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| [`kptdev/krm-functions-catalog`](kptdev/krm-functions-catalog)                                 | [`krm-functions-catalog-validate`](kptdev/krm-functions-catalog/cmd/validate), [`pkg/krmignore`](kptdev/krm-functions-catalog/pkg/krmignore), [`pkg/setters`](kptdev/krm-functions-catalog/pkg/setters)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| [`kubernetes-sigs/controller-tools`](kubernetes-sigs/controller-tools)                         | [`controller-gen`](kubernetes-sigs/controller-tools/cmd/controller-gen) (bindings)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| [`kubernetes-sigs/kustomize`](kubernetes-sigs/kustomize)                                       | [`kustomize`](kubernetes-sigs/kustomize/cmd/kustomize) (bindings), [`kustomize-transform`](kubernetes-sigs/kustomize/cmd/transform/.dagger), [`kustomize-validate`](kubernetes-sigs/kustomize/cmd/validate), [`pkg/krm`](kubernetes-sigs/kustomize/pkg/krm), [`pkg/krm/fetch`](kubernetes-sigs/kustomize/pkg/krm/fetch), [`pkg/krm/function`](kubernetes-sigs/kustomize/pkg/krm/function), [`pkg/kustomization`](kubernetes-sigs/kustomize/pkg/kustomization), [`pkg/transform`](kubernetes-sigs/kustomize/pkg/transform), [`pkg/transform/transformtest`](kubernetes-sigs/kustomize/pkg/transform/transformtest), [`pkg/version`](kubernetes-sigs/kustomize/pkg/version), [`pkg/version/policy`](kubernetes-sigs/kustomize/pkg/version/policy)                                                                                                                                                                                                                                                                  |
| [`mvdan/gofumpt`](mvdan/gofumpt)                                                               | [`gofumpt`](mvdan/gofumpt/cmd/gofumpt)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| [`mvdan/sh`](mvdan/sh)                                                                         | [`shfmt`](mvdan/sh/cmd/shfmt), [`pkg/script`](mvdan/sh/pkg/script)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| [`npm/cli`](npm/cli)                                                                           | [`npm`](npm/cli/cmd/npm), KRM function `npm/cli`, [`pkg/registry`](npm/cli/pkg/registry)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| [`open-telemetry/opentelemetry-collector`](open-telemetry/opentelemetry-collector)             | [`pkg/traced`](open-telemetry/opentelemetry-collector/pkg/traced), [`cmd/traced`](open-telemetry/opentelemetry-collector/cmd/traced)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| [`prettier/prettier`](prettier/prettier)                                                       | [`prettier`](prettier/prettier/cmd/prettier)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| [`project-zot/zot`](project-zot/zot)                                                           | [`zot`](project-zot/zot/cmd/zot)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| [`rhysd/actionlint`](rhysd/actionlint)                                                         | [`actionlint`](rhysd/actionlint/cmd/actionlint), [`actionlint-validate`](rhysd/actionlint/cmd/validate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| [`rust-lang/cargo`](rust-lang/cargo)                                                           | [`cargo`](rust-lang/cargo/cmd/cargo), KRM function `rust-lang/cargo`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| [`siderolabs/conform`](siderolabs/conform)                                                     | [`conform`](siderolabs/conform/cmd/conform) (bindings), [`conform-validate`](siderolabs/conform/cmd/validate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| [`siderolabs/discovery-service`](siderolabs/discovery-service)                                 | [`discovery-service`](siderolabs/discovery-service/cmd/discovery-service)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| [`siderolabs/image-factory`](siderolabs/image-factory)                                         | [`image-factory`](siderolabs/image-factory/cmd/image-factory), [`image-factory-validate`](siderolabs/image-factory/cmd/validate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| [`siderolabs/importvet`](siderolabs/importvet)                                                 | [`importvet`](siderolabs/importvet/cmd/importvet), [`importvet-transform`](siderolabs/importvet/cmd/transform), [`importvet-validate`](siderolabs/importvet/cmd/validate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| [`siderolabs/omni`](siderolabs/omni)                                                           | [`omni`](siderolabs/omni/cmd/omni), [`omni-validate`](siderolabs/omni/cmd/validate), [`omnictl`](siderolabs/omni/cmd/omnictl) (bindings), [`pkg/cluster/template`](siderolabs/omni/pkg/cluster/template)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| [`siderolabs/talemu`](siderolabs/talemu)                                                       | [`talemu`](siderolabs/talemu/cmd/talemu) (bindings)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| [`siderolabs/talos`](siderolabs/talos)                                                         | [`talos`](siderolabs/talos/cmd/talos), [`talos-transform`](siderolabs/talos/cmd/transform), [`talos-validate`](siderolabs/talos/cmd/validate), [`talosctl`](siderolabs/talos/cmd/talosctl) (bindings), [`pkg/compat`](siderolabs/talos/pkg/compat), [`pkg/fleet`](siderolabs/talos/pkg/fleet), [`pkg/port`](siderolabs/talos/pkg/port)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| [`sigstore/cosign`](sigstore/cosign)                                                           | [`cosign`](sigstore/cosign/cmd/cosign) (bindings), [`cosign-transform`](sigstore/cosign/cmd/transform), [`cosign-validate`](sigstore/cosign/cmd/validate), [`pkg/policy`](sigstore/cosign/pkg/policy), [`pkg/sigstore`](sigstore/cosign/pkg/sigstore)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| [`spf13/cobra`](spf13/cobra)                                                                   | [`cobra-generate`](spf13/cobra/cmd/generate)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| [`tamasfe/taplo`](tamasfe/taplo)                                                               | [`taplo`](tamasfe/taplo/cmd/taplo)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| [`wolfi-dev/os`](wolfi-dev/os)                                                                 | [`wolfi`](wolfi-dev/os/cmd/wolfi), [`pkg/wolfios`](wolfi-dev/os/pkg/wolfios)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| [`yaml/go-yaml`](yaml/go-yaml)                                                                 | [`pkg/inplace`](yaml/go-yaml/pkg/inplace)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| [`yoheimuta/protolint`](yoheimuta/protolint)                                                   | [`protolint`](yoheimuta/protolint/cmd/protolint)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |

</details>

<!-- END projects -->

## Dependencies

An arrow leads from a project to each project whose module one of its modules
calls, drawn from the clients `dagger.toml` records, which
`dagger-generate/config` writes from the code's imports.

<!-- BEGIN dependencies -->

<details><summary>77 dependencies</summary>

```mermaid
flowchart LR
  alecthomas_kingpin[alecthomas/kingpin] --> spf13_cobra[spf13/cobra]
  anchore_grype[anchore/grype] --> kubernetes_sigs_kustomize[kubernetes-sigs/kustomize]
  anchore_grype[anchore/grype] --> spf13_cobra[spf13/cobra]
  anchore_grype[anchore/grype] --> wolfi_dev_os[wolfi-dev/os]
  anchore_syft[anchore/syft] --> spf13_cobra[spf13/cobra]
  anchore_syft[anchore/syft] --> wolfi_dev_os[wolfi-dev/os]
  betterleaks_betterleaks[betterleaks/betterleaks] --> golang_go[golang/go]
  betterleaks_betterleaks[betterleaks/betterleaks] --> spf13_cobra[spf13/cobra]
  betterleaks_betterleaks[betterleaks/betterleaks] --> wolfi_dev_os[wolfi-dev/os]
  bufbuild_buf[bufbuild/buf] --> spf13_cobra[spf13/cobra]
  bufbuild_buf[bufbuild/buf] --> wolfi_dev_os[wolfi-dev/os]
  cbomkit_cbomkit_theia[cbomkit/cbomkit-theia] --> golang_go[golang/go]
  cbomkit_cbomkit_theia[cbomkit/cbomkit-theia] --> spf13_cobra[spf13/cobra]
  cbomkit_cbomkit_theia[cbomkit/cbomkit-theia] --> wolfi_dev_os[wolfi-dev/os]
  coderabbitai_coderabbit[coderabbitai/coderabbit] --> wolfi_dev_os[wolfi-dev/os]
  conventional_commits_conventionalcommits_org[conventional-commits/conventionalcommits.org] --> wolfi_dev_os[wolfi-dev/os]
  dagger_dagger[dagger/dagger] --> golang_go[golang/go]
  dagger_dagger[dagger/dagger] --> golang_vuln[golang/vuln]
  dagger_dagger[dagger/dagger] --> tamasfe_taplo[tamasfe/taplo]
  dagger_dagger[dagger/dagger] --> wolfi_dev_os[wolfi-dev/os]
  davidanson_markdownlint_cli2[davidanson/markdownlint-cli2] --> npm_cli[npm/cli]
  github_codeql_action[github/codeql-action] --> golang_go[golang/go]
  github_codeql_action[github/codeql-action] --> wolfi_dev_os[wolfi-dev/os]
  golang_go[golang/go] --> spf13_cobra[spf13/cobra]
  golang_go[golang/go] --> wolfi_dev_os[wolfi-dev/os]
  golang_tools[golang/tools] --> golang_go[golang/go]
  golang_tools[golang/tools] --> wolfi_dev_os[wolfi-dev/os]
  golang_vuln[golang/vuln] --> golang_go[golang/go]
  golang_vuln[golang/vuln] --> wolfi_dev_os[wolfi-dev/os]
  golangci_golangci_lint[golangci/golangci-lint] --> golang_go[golang/go]
  golangci_golangci_lint[golangci/golangci-lint] --> spf13_cobra[spf13/cobra]
  golangci_golangci_lint[golangci/golangci-lint] --> wolfi_dev_os[wolfi-dev/os]
  koalaman_shellcheck[koalaman/shellcheck] --> mvdan_sh[mvdan/sh]
  koalaman_shellcheck[koalaman/shellcheck] --> wolfi_dev_os[wolfi-dev/os]
  kubernetes_sigs_controller_tools[kubernetes-sigs/controller-tools] --> wolfi_dev_os[wolfi-dev/os]
  kubernetes_sigs_kustomize[kubernetes-sigs/kustomize] --> anchore_syft[anchore/syft]
  kubernetes_sigs_kustomize[kubernetes-sigs/kustomize] --> cbomkit_cbomkit_theia[cbomkit/cbomkit-theia]
  kubernetes_sigs_kustomize[kubernetes-sigs/kustomize] --> golang_go[golang/go]
  kubernetes_sigs_kustomize[kubernetes-sigs/kustomize] --> golang_vuln[golang/vuln]
  kubernetes_sigs_kustomize[kubernetes-sigs/kustomize] --> sigstore_cosign[sigstore/cosign]
  kubernetes_sigs_kustomize[kubernetes-sigs/kustomize] --> spf13_cobra[spf13/cobra]
  kubernetes_sigs_kustomize[kubernetes-sigs/kustomize] --> wolfi_dev_os[wolfi-dev/os]
  mvdan_gofumpt[mvdan/gofumpt] --> wolfi_dev_os[wolfi-dev/os]
  mvdan_sh[mvdan/sh] --> wolfi_dev_os[wolfi-dev/os]
  npm_cli[npm/cli] --> wolfi_dev_os[wolfi-dev/os]
  prettier_prettier[prettier/prettier] --> npm_cli[npm/cli]
  project_zot_zot[project-zot/zot] --> golang_go[golang/go]
  rhysd_actionlint[rhysd/actionlint] --> koalaman_shellcheck[koalaman/shellcheck]
  rhysd_actionlint[rhysd/actionlint] --> wolfi_dev_os[wolfi-dev/os]
  rust_lang_cargo[rust-lang/cargo] --> wolfi_dev_os[wolfi-dev/os]
  siderolabs_conform[siderolabs/conform] --> golang_go[golang/go]
  siderolabs_conform[siderolabs/conform] --> spf13_cobra[spf13/cobra]
  siderolabs_conform[siderolabs/conform] --> wolfi_dev_os[wolfi-dev/os]
  siderolabs_image_factory[siderolabs/image-factory] --> project_zot_zot[project-zot/zot]
  siderolabs_image_factory[siderolabs/image-factory] --> wolfi_dev_os[wolfi-dev/os]
  siderolabs_importvet[siderolabs/importvet] --> golang_go[golang/go]
  siderolabs_importvet[siderolabs/importvet] --> golang_tools[golang/tools]
  siderolabs_importvet[siderolabs/importvet] --> kubernetes_sigs_kustomize[kubernetes-sigs/kustomize]
  siderolabs_omni[siderolabs/omni] --> dexidp_dex[dexidp/dex]
  siderolabs_omni[siderolabs/omni] --> golang_go[golang/go]
  siderolabs_omni[siderolabs/omni] --> siderolabs_talemu[siderolabs/talemu]
  siderolabs_omni[siderolabs/omni] --> spf13_cobra[spf13/cobra]
  siderolabs_omni[siderolabs/omni] --> wolfi_dev_os[wolfi-dev/os]
  siderolabs_talemu[siderolabs/talemu] --> golang_go[golang/go]
  siderolabs_talemu[siderolabs/talemu] --> spf13_cobra[spf13/cobra]
  siderolabs_talemu[siderolabs/talemu] --> wolfi_dev_os[wolfi-dev/os]
  siderolabs_talos[siderolabs/talos] --> golang_go[golang/go]
  siderolabs_talos[siderolabs/talos] --> kubernetes_sigs_kustomize[kubernetes-sigs/kustomize]
  siderolabs_talos[siderolabs/talos] --> siderolabs_discovery_service[siderolabs/discovery-service]
  siderolabs_talos[siderolabs/talos] --> spf13_cobra[spf13/cobra]
  siderolabs_talos[siderolabs/talos] --> wolfi_dev_os[wolfi-dev/os]
  sigstore_cosign[sigstore/cosign] --> spf13_cobra[spf13/cobra]
  sigstore_cosign[sigstore/cosign] --> wolfi_dev_os[wolfi-dev/os]
  tamasfe_taplo[tamasfe/taplo] --> rust_lang_cargo[rust-lang/cargo]
  tamasfe_taplo[tamasfe/taplo] --> wolfi_dev_os[wolfi-dev/os]
  yoheimuta_protolint[yoheimuta/protolint] --> golang_go[golang/go]
  yoheimuta_protolint[yoheimuta/protolint] --> wolfi_dev_os[wolfi-dev/os]
```

</details>

<!-- END dependencies -->
