# toolchains

Every module of the workspace, under the upstream project it wraps, such as
`golang/go`, `cli/cli` or `kubernetes-sigs/kustomize`. Inside a project, `cmd/`
holds one module per job, named by the kind of job, as the README maps them.
Each project's README describes its modules: the tables in it are generated, and
the rest says what a reader would not guess from them.

## Contracts

Each kind of module holds to one contract, so every module of a kind is used the
same way, whether a generator wrote it or a person did. The
[`daggerkind`](golangci/golangci-lint#the-workspaces-linters) linter checks what
the code can show.

| Kind            | Module                                                               | Contract                                          |
| :-------------- | :------------------------------------------------------------------- | :------------------------------------------------ |
| Toolchain       | `<tool>`, in `cmd/<tool>`                                            | [The tool, at a pinned version](#toolchain)       |
| Service         | `<server>`, in `cmd/<server>`                                        | [A server other modules bind](#service)           |
| Check           | `<project>-validate`, in `cmd/validate`                              | [Fails when the workspace breaks a rule](#check)  |
| Generator       | `<project>-transform`, in `cmd/transform` or `cmd/transform/.dagger` | [Brings files up to date](#generator)             |
| Writer          | `<project>-generate`, in `cmd/generate`                              | [Writes code for other modules](#writer)          |
| Pin transformer | none: `api/v1alpha1` and `cmd/transform`                             | [Keeps one kind of pin current](#pin-transformer) |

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
- It reports the version it pins, read from its `env.yaml` by setter, through
  `Pinned()`.
- Its `Ctr`, the container with the tool as its entrypoint, can be rebuilt
  around another container through `WithCtr`. A tool whose install its own
  generator writes, such as an npm lock, has no `Ctr`, so a stale lock fails
  only the generator that fixes it.
- Its generators write only its own directory: the `<tool>/bindings` generator
  of a Cobra or kingpin CLI, which regenerates its methods from the tool's help,
  and the `<tool>/lock` generator of an npm CLI.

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
  Dagger shows and the checks table lists.
- A check reads the workspace and writes nothing, and needs no credentials.

### Generator

- A module whose name ends in `-transform` holds generators, functions marked
  `+generate`, and no check.
- Each returns the changeset that brings the files it owns up to date, and its
  doc comment opens with a one-line summary of what it writes.
- Its stale check, which Dagger gives it, is its validation: it fails when the
  generator would change a committed file.

### Writer

- A module whose name ends in `-generate` writes code for other modules, such as
  a toolchain's bindings, and holds no check.
- Its output is committed, and a generator writes it, `<tool>/bindings` for a
  toolchain's bindings, so its stale check holds it to date.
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

- [`cli/cli`](cli/cli): GitHub release assets
- [`git/git`](git/git): Git tags and branches
- [`alpinelinux/apk-tools`](alpinelinux/apk-tools): Alpine and Wolfi packages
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

1. Write it in `toolchains/<owner>/<repo>/cmd/<name>`, with a
   `dagger-module.toml` that names it and a `main.go` that holds to its kind's
   contract. For a CLI, run
   `dagger call dagger-generate toolchain --repo=<repo> --pkg=<pkg> -y` instead,
   as [`dagger-generate`](dagger/dagger) shows.
2. Pin what it installs or runs in the module's `env.yaml`, with a `# kpt-set`
   setter naming its source. A service's image is pinned by digest, with a rule
   for its signer in [`policy.yaml`](sigstore/cosign/policy.yaml).
3. Run `dagger call transform reconcile -y`, which writes the rest of a
   toolchain module from its record, records the module and the clients it
   imports in `dagger.toml`, writes its generated code, and runs its own
   generators, such as `<tool>/bindings`.
4. Run `dagger check`.

A tool that only formats or fixes files, such as gofumpt, Prettier, shfmt or
taplo, needs no module beyond its toolchain.
