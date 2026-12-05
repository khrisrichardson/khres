# dagger/dagger

<!-- BEGIN modules -->

| Module            | Path                           | What it is                                                                                                                                                              |
| :---------------- | :----------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `dagger-generate` | [`cmd/generate`](cmd/generate) | A Dagger module that writes Dagger modules                                                                                                                              |
| `dagger-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's Dagger modules: their names, their projects' READMEs, the frameworks their toolchain records name, and no empty directories |

<!-- END modules -->

`dagger-generate` writes Dagger modules for this repository, and the
`dagger.toml` that records them. Its `toolchain` function turns a CLI into a
toolchain module. By default, the module installs a Go CLI the first way that
qualifies:

1. **Wolfi**: the Wolfi package of the latest release, named after the CLI or
   after it and its major version, such as `tool-3`, built with a Go no older
   than this workspace's. It skips the build and carries Wolfi's dependency
   fixes.
2. **Release**: the latest GitHub release's `<bin>-linux-amd64` and
   `<bin>-linux-arm64` assets, each with a Sigstore bundle and all with digests,
   signed keyless by a workflow of the repository at that tag. The module
   installs on the pinned digest alone.
3. **Source**: built from the pinned tag, with this workspace's Go.

`--install` changes that:

- `wolfi`, `release` or `source` names the form, which must qualify, or the
  generator says why not. `source` builds the CLI here instead of installing a
  prebuilt binary, as when a tagged release fixes a vulnerability the binary
  carries.
- `npm` installs a CLI published as an npm package, the one `--npm-package`
  names, from a lockfile the module's own `<tool>/lock` generator writes.
- `--branch`, in place of a tag, builds from the head of a branch, for a CLI
  that needs changes no release has yet.

What the module gets:

- A CLI whose own packages import cobra or kingpin, as `go list` reads them at
  the pinned commit, gets a bindings generator, with one method per subcommand.
  Any other CLI is flag-based, and gets `run`, `check` and `directory` instead.
- Every Wolfi package its `env.yaml` pins, so a CLI that runs another program,
  such as `git`, gets it from one pin there.
- `pinned`, which returns the version it pins, so a module that must build
  against the same one reads it there rather than pinning it again.
- For a new project, a README saying what the tool is, where it comes from and
  how the module installs it. Say there what the tool is for here; a project
  that already has a README keeps it.

```bash
dagger call dagger-generate toolchain --repo=github.com/example/tool --pkg=cmd/tool -y
dagger generate --generator=dagger-generate/config -y # records it and its clients in dagger.toml
dagger generate --generator=go-sdk/generate -y
dagger generate --generator=tool/bindings -y
```

| Argument              | Meaning                                                                                                                                            |
| :-------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--repo`              | The CLI's Git repository, e.g. `github.com/example/tool`                                                                                           |
| `--pkg`               | Its main package, relative to the repository root. The nearest `go.mod` above it is the module it is built in, so `replace` directives are honored |
| `--tag`               | The tag to pin; by default the newest release, SemVer without a pre-release                                                                        |
| `--branch`            | A branch to pin in place of a tag: the commit at its head, built from source                                                                       |
| `--name`              | The binary and module name; by default the last element of `--pkg`                                                                                 |
| `--about`             | What the CLI is, as a phrase after its name in the module's description, e.g. `the example CLI`                                                    |
| `--framework`         | `cobra`, `kingpin` or `flag`; by default the one the CLI's own packages import, or `flag` when they import neither                                 |
| `--depth`             | How many subcommand levels the bindings cover; 3 by default                                                                                        |
| `--silent-when-clean` | For a flag CLI that exits zero when it has findings: `check` fails when the CLI prints anything                                                    |
| `--install`           | `auto` (the default), or `wolfi`, `release` or `source`, which must qualify, or `npm`                                                              |
| `--npm-package`       | For `--install=npm`, the npm package that publishes the CLI                                                                                        |
| `--args`              | A flag CLI's default arguments, such as `./...`, when it is called with none                                                                       |
| `--go-runtime`        | For a flag CLI that reads Go code, such as a linter: it runs in the Go toolchain, with the source mounted, which it needs to load packages         |
| `--packages`          | Packages the CLI runs with besides itself, such as `git`: Wolfi packages, or npm packages for an npm CLI, each pinned in `env.yaml`                |
| `--env`               | Environment variables the CLI runs with, each `KEY=VALUE`, such as one that turns off its check for a newer release                                |

## dagger.toml

`dagger-generate/config` writes `dagger.toml`'s modules and clients, so nobody
does by hand. A module is a directory with a `dagger-module.toml`, which names
it. Its clients are the modules its hand-written Go imports from
`internal/dagger/clients/`. Config initializes a module scope `dagger.toml`
lacks, removes one whose directory is gone, and adds and removes clients, all
through Dagger's `Workspace` API (`withInitModule`, `withClient`,
`withoutClient`, `withoutModule`), the calls the `dagger` CLI makes, with no CLI
in between. It returns `dagger.toml` alone: the generated code is
`go-sdk/generate`'s. The SDK and the module settings stay as written. Its stale
check fails when `dagger.toml` drifts from the code.

Config also removes every client directory no recorded client generates, so a
client dropped from `dagger.toml` by hand is caught by the same stale check.

A new client is the exception, because Go code can't import a package that
doesn't exist yet. To add one, run `dagger module client add <path>` from the
module's directory, where `<path>` is the directory of the module it calls. That
records the client and generates its package, and from then on Config keeps it
in step with the imports.

## The engine

The modules target the Dagger release `targetVersion` in `dagger.toml` names,
and a CLI and engine of another release may not speak to them, so the version
lives there alone. `dagger-generate/engine` writes every value whose setter
names `dagger.toml`, in any YAML file of the workspace: the release, the
release's engine image by digest, resolved from the registry, and the SHA-256 of
the release's CLI archive for each platform, from Dagger's published checksums,
which CI's and the dev container's installs verify the archive against. Each
step that runs [`.github/actions/dagger`](../../../.github/actions/dagger) takes
all three as inputs:

```yaml
version: v1.0.0-beta.31 # kpt-set: ${dagger.toml}
sha256: c5befd46… # kpt-set: ${dagger.toml@linux/amd64}
engine: registry.dagger.io/engine:v1.0.0-beta.31@sha256:3bfc… # kpt-set: registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}
```

A step whose inputs lack those setters fails the generator, since a value
written by a generator but read as written by hand invites an edit the next run
reverts. An upgrade is one edit, to `targetVersion`, and CI and the dev
container follow it. Dagger signs neither the engine image nor the CLI, so the
digests fix them without proving who built them. Its stale check fails when a
pin names another release.

CI and the dev container set `DO_NOT_TRACK=1`, so the CLI sends Dagger no usage
telemetry; set it in your own shell to do the same. The toolchains turn off
their own checks for a newer release where they make one: syft's and grype's
through the `env` of their `toolchain.yaml`, and npm's through
`--no-update-notifier`.

## Re-rendering

`toolchain` records how it wrote a module in the module's `toolchain.yaml`: its
arguments, and what it resolved from them that only the network can say again,
such as the Wolfi package's binary path. `dagger-generate/toolchains` writes
every recorded module again from the current templates, so a template change
reaches the modules already written. It writes only what the templates own for
good, the Go sources and `.gitignore`, `toolchain.yaml` itself, rewritten from
the same record, and a `.gitattributes` that marks each of those files
`khres-written-by=dagger-generate/toolchains`, so a reviewer can tell them from
the module's hand-written files. It leaves `env.yaml`, `go.mod` and `go.sum`
alone, and `dagger-module.toml` to the SDK. Its stale check fails on a module
that drifted from its templates.

A record's framework can go stale without a template change: a later release of
the CLI may move to another one, and the version a module installs can move
without `toolchain` writing it again. `dagger-validate/frameworks` reads the
CLI's imports again at the version `env.yaml` pins, as `toolchain` did, and
fails on a record that names another framework. The record model and that rule
live in [`pkg/toolchain`](pkg/toolchain), which both modules import.

The record nests as the domain does: the CLI, the framework it reads its
commands with, and how the module installs it. A framework and an install form
each hold only the fields that apply to them: a depth only for a command tree,
and a package and binary path only for a Wolfi install. So a record cannot hold
a field its form ignores, and a record that names two forms, or none, fails:

```yaml
cli:
  repo: github.com/golang/tools
  pkg: cmd/deadcode
framework:
  flag: # or cobra or kingpin, with a depth
    args: [-test, ./...]
    goRuntime: true
    silentWhenClean: true
install:
  source: # or wolfi, with apk and binPath, or release: {}
    module: .
    main: ./cmd/deadcode
```

## The workspace library

[`pkg/workspace`](pkg/workspace) is a plain Go package that the workspace's
Dagger modules import, as the KRM functions import
[`kubernetes-sigs/kustomize/pkg`](../../kubernetes-sigs/kustomize/pkg). Dagger
modules cannot pass a callback to each other, but a Go package can take one. It
holds what every check and generator needs to agree on, as its doc comments say,
and reads and writes setters with the
[setters library](../../kptdev/krm-functions-catalog), which the KRM library
reads them with too:

<!-- BEGIN library -->

<details><summary>48 library</summary>

| Function                                                             | What it does                                                                                                                                                                                                                                                                                                                                         |
| :------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`MainObject(name)`](pkg/daggername/daggername.go#L18)               | Returns the name of the main object of the Dagger module named name: its name in Pascal case, as my-module gives MyModule                                                                                                                                                                                                                            |
| [`Clients(contents)`](pkg/daggertoml/daggertoml.go#L43)              | Returns the clients the dagger.toml text in contents records, by the directory of the scope that records them, each client by its directory: the scope of every SDK, each directory cleaned, as ./toolchains/a gives toolchains/a                                                                                                                    |
| [`Modules(contents)`](pkg/daggertoml/daggertoml.go#L21)              | Returns the workspace's own modules, by name, with each one's directory, as the dagger.toml text in contents records them                                                                                                                                                                                                                            |
| [`TargetVersion(config)`](pkg/daggertoml/daggertoml.go#L68)          | Returns the engine release a dagger.toml's go SDK generates modules for: the targetVersion its go SDK module sets                                                                                                                                                                                                                                    |
| [`Certificate(host, lifetime)`](pkg/selfsigned/selfsigned.go#L29)    | Returns a self-signed ECDSA P-256 certificate for host, valid for lifetime from an hour ago, so a clock a little behind accepts it, and its private key, both PEM encoded                                                                                                                                                                            |
| [`FrameworkOf(imports)`](pkg/toolchain/framework.go#L34)             | Returns the framework a CLI's own import paths, imports, name: cobra or kingpin, or flag when they name neither                                                                                                                                                                                                                                      |
| [`FrameworkOfList(listJSON)`](pkg/toolchain/framework.go#L56)        | Returns the framework a CLI reads its commands with, from the output of go list -deps -json for its main package: what its own packages import, as golist.OwnImports reads them, named by FrameworkOf                                                                                                                                                |
| [`Marshal(r)`](pkg/toolchain/record.go#L171)                         | Returns r as YAML in the workspace's style: two spaces deep, with a sequence at its parent key's indentation                                                                                                                                                                                                                                         |
| [`Parse(contents)`](pkg/toolchain/record.go#L159)                    | Parses a record                                                                                                                                                                                                                                                                                                                                      |
| [`AssetSetter(repo, name)`](pkg/toolchain/setters.go#L10)            | Returns the setter of the tag and digest of the asset name of the latest release of repo, owner/name, as a release install pins it                                                                                                                                                                                                                   |
| [`NpmSetter(name)`](pkg/toolchain/setters.go#L25)                    | Returns the setter of the version of the npm package name, scoped or not, as an npm install pins it                                                                                                                                                                                                                                                  |
| [`SourceSetter(repo)`](pkg/toolchain/setters.go#L18)                 | Returns the setter of the tag of the Git repository at URL repo, and with ?ref/hash/string of the commit it names, as a source install pins them                                                                                                                                                                                                     |
| [`PinnedCommit(env, setter)`](pkg/workspace/digest.go#L61)           | Returns the tag and the commit that the Git setter setter pins in env, the contents of a YAML file of pins such as a module's env.yaml, written as ${setter}@sha1:${setter?ref/hash/string}: the tag a build is of, and the object ID of the commit it checks out, without its algorithm, as git and Dagger take one                                 |
| [`PinnedDigest(env, setter)`](pkg/workspace/digest.go#L45)           | Returns the tag and the digest, \<algorithm>:\<hex>, that the bare setter setter pins in env, as tag@\<algorithm>:\<hex>, as a release asset is pinned by its release and the SHA-256 of its content                                                                                                                                                 |
| [`SplitDigest(value)`](pkg/workspace/digest.go#L26)                  | Splits a pin's value, tag@\<algorithm>:\<hex>, into the tag and the digest, \<algorithm>:\<hex>, as an image or a release asset is pinned by tag and digest, and a source build by tag and commit                                                                                                                                                    |
| [`InEnv(err)`](pkg/workspace/env.go#L18)                             | Returns err, an error reading a module's env.yaml, naming the file and the module whose it is, so an error that passes up through the modules that call this one says where to look                                                                                                                                                                  |
| [`EnvPins(env, keep, none)`](pkg/workspace/envpins.go#L26)           | Returns the packages of one kind that env, the contents of an env.yaml, pins, as a map of each package's name to the version its setter writes                                                                                                                                                                                                       |
| [`Explain(err)`](pkg/workspace/exec.go#L17)                          | Returns err with the output of the command that failed, when it is a failed exec: a tool's own message says what is wrong, where the exec error alone says only that it exited non-zero                                                                                                                                                              |
| [`BareSetter(template)`](pkg/workspace/keys.go#L52)                  | Returns the setter a template pins one value by: its one setter, alone or inside a longer value, as git=${S}, or the setter it opens with when every other setter of the template extends it, as a source build's tag and commit, ${S}@sha1:${S?ref/hash/string}, extend S                                                                           |
| [`Key(setter)`](pkg/workspace/keys.go#L24)                           | Returns the key a value pinned by the bare setter setter goes under: the setter itself, without its scheme, upper-cased, with every run of characters that are neither letters nor digits written as one underscore                                                                                                                                  |
| [`MisnamedKey(p)`](pkg/workspace/keys.go#L73)                        | Reports whether a pin's key should be Key of its setter and is not: an upper-case key whose template pins one value by a bare setter, as BareSetter reads one                                                                                                                                                                                        |
| [`Pinned(env, setter)`](pkg/workspace/keys.go#L86)                   | Returns what the bare setter setter pins in env, the contents of a YAML file of pins such as a module's env.yaml                                                                                                                                                                                                                                     |
| [`DaggerModuleName(modulePath)`](pkg/workspace/module.go#L18)        | Returns the name of the Dagger module whose Go module path is modulePath, as Dagger names it, dagger/\<name>, and false for any other Go module                                                                                                                                                                                                      |
| [`ModuleDir(ctx)`](pkg/workspace/module.go#L36)                      | Returns the directory of the calling module in the workspace, such as toolchains/o/r/cmd/tool, so a module never spells its own path                                                                                                                                                                                                                 |
| [`ModuleHome(source)`](pkg/workspace/module.go#L30)                  | Returns the directory a module's source stands for: the source itself, or, for a module whose code sits in a .dagger directory beside what it builds, as a KRM function's does, the directory that holds it                                                                                                                                          |
| [`WithModuleDirectory(ctx, ws, dir)`](pkg/workspace/module.go#L65)   | Returns the change that writes the files of dir into the calling module's directory, keeping the files dir does not hold, the way a module's generator writes several of its own files, such as an npm lock                                                                                                                                          |
| [`WithModuleFile(ctx, ws, name, file)`](pkg/workspace/module.go#L47) | Returns the change that writes file as name in the calling module's directory, the way a module's generator writes its own generated file, such as commands.gen.go                                                                                                                                                                                   |
| [`NamesSource(setter)`](pkg/workspace/names.go#L27)                  | Reports whether setter names the source its value comes from: a URL, such as <https://github.com/siderolabs/talos.git> or, for a second policy on that repository, <https://github.com/siderolabs/talos.git?next>; or an image repository whose first element is its registry's host, such as registry.k8s.io/kube-apiserver or docker.io/alpine:tag |
| [`SetterFile(setter)`](pkg/workspace/names.go#L14)                   | Returns the workspace file setter names, such as dagger.toml in ${dagger.toml@digest} or schematic.yaml in ${schematic.yaml}: a file name with an extension, before any "@" that selects part of what is derived from it                                                                                                                             |
| [`ParsePins(line)`](pkg/workspace/pins.go#L86)                       | Reads one pin line, without its file: a Pin for each setter its template names, in the order it names them                                                                                                                                                                                                                                           |
| [`Pins(ctx, dir)`](pkg/workspace/pins.go#L52)                        | Returns every pin in the YAML files of dir, but those .krmignore tells the pin transformers to leave alone, such as examples that keep stale pins on purpose, read as the transformers read it                                                                                                                                                       |
| [`IsRole(dir)`](pkg/workspace/project.go#L23)                        | Reports whether dir, a directory under a project's cmd, holds a module that does a job for the project, generate, transform or validate, rather than one that builds or runs one of its tools                                                                                                                                                        |
| [`LocalModule(source)`](pkg/workspace/project.go#L47)                | Reports whether a module source names a directory of the workspace, not a module elsewhere: a path whose first element holds no dot, as a host does, or starts with one, as ./ and .dagger do                                                                                                                                                        |
| [`Project(p)`](pkg/workspace/project.go#L30)                         | Returns the name of the project that p is, or is in, such as o/r for toolchains/o/r/cmd/tool, and false for a path in no project                                                                                                                                                                                                                     |
| [`ProjectDir(name)`](pkg/workspace/project.go#L40)                   | Returns the directory of the project named name, such as toolchains/o/r for o/r                                                                                                                                                                                                                                                                      |
| [`Within(file, dir)`](pkg/workspace/project.go#L54)                  | Reports whether file is dir or inside it; every path is inside ".", the workspace root                                                                                                                                                                                                                                                               |
| [`Search(ctx, dir, pattern, globs)`](pkg/workspace/search.go#L21)    | Returns each file of dir that a glob matches with a line pattern, a regular expression, matches, and its matching lines                                                                                                                                                                                                                              |
| [`Certificate(host, lifetime, prefix)`](pkg/workspace/secret.go#L32) | Returns a self-signed certificate for host, valid for lifetime, as selfsigned.Certificate makes it, PEM encoded, and its private key as a secret named prefix and a digest of the certificate                                                                                                                                                        |
| [`Secret(prefix, content, value)`](pkg/workspace/secret.go#L25)      | Returns value as a Dagger secret named by SecretName                                                                                                                                                                                                                                                                                                 |
| [`SecretName(prefix, content)`](pkg/workspace/secret.go#L19)         | Returns the name of the secret prefix and content name: prefix, then a digest of content, so values whose content differs never share a secret, and one value set twice in a run is one secret                                                                                                                                                       |
| [`Authored(ctx, dir, pattern)`](pkg/workspace/workspace.go#L68)      | Returns the files in dir matching pattern that no generator writes: the ones a formatter or linter should look at                                                                                                                                                                                                                                    |
| [`Each(ctx, mods, fn)`](pkg/workspace/workspace.go#L171)             | Runs fn in every module at once and reports every failure, each prefixed with its module, not just the first                                                                                                                                                                                                                                         |
| [`EachChange(ctx, src, mods, fn)`](pkg/workspace/workspace.go#L180)  | Computes fn's changeset in every module at once, and returns them merged onto src, or every failure: fn's own, or its changeset's                                                                                                                                                                                                                    |
| [`Generated(attrs)`](pkg/workspace/workspace.go#L82)                 | Returns the patterns a .gitattributes file marks linguist-generated (set, or set to true)                                                                                                                                                                                                                                                            |
| [`GoModules(ctx, src)`](pkg/workspace/workspace.go#L121)             | Lists the Go modules in src, sorted by path                                                                                                                                                                                                                                                                                                          |
| [`Repository(ws)`](pkg/workspace/workspace.go#L43)                   | Returns the workspace's files that a pin transformer is built from: the Sources, without any .dagger directory or node_modules directory                                                                                                                                                                                                             |
| [`Sources(ws)`](pkg/workspace/workspace.go#L31)                      | Returns the workspace's files: everything but .git and what .gitignore ignores                                                                                                                                                                                                                                                                       |
| [`WithoutGenerated(ctx, dir)`](pkg/workspace/workspace.go#L54)       | Returns dir without the files its .gitattributes marks linguist-generated: the ones a generator writes, whose stale check, not a formatter or linter, decides whether they are right                                                                                                                                                                 |

</details>

<!-- END library -->

## No empty directories

`dagger-validate/empty-directories` fails when the workspace has an empty
directory. Dagger's cache keys a directory by its whole tree, empty directories
included, but git stores none. A checkout holding one is therefore a different
input from every clone of the same commit, and a clone re-runs every check that
reads the workspace, though every file matches.

## Project layout

`dagger-validate/module-names` holds a module's name to its directory: one in
`cmd/<tool>` is named `<tool>`, as its binary is, and one in `cmd/generate`,
`cmd/transform` or `cmd/validate` ends in `-generate`, `-transform` or
`-validate`. So the name follows from the path, and the path from the name.

## Running it

<!-- BEGIN running -->

| Command                                                                                        | What it does                                                                     |
| :--------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------- |
| [`dagger call dagger-generate --help`](cmd/generate)                                           | lists the functions of `dagger-generate`                                         |
| [`dagger call dagger-validate --help`](cmd/validate)                                           | lists the functions of `dagger-validate`                                         |
| [`dagger check dagger-validate/empty-directories`](cmd/validate/main.go#L31)                   | fails when the workspace has an empty directory                                  |
| [`dagger check dagger-validate/frameworks`](cmd/validate/frameworks.go#L33)                    | fails when a toolchain record names a framework its CLI does not use             |
| [`dagger check dagger-validate/module-names`](cmd/validate/layout.go#L56)                      | fails when a module is not named for its directory                               |
| [`dagger check dagger-validate/project-readmes`](cmd/validate/layout.go#L29)                   | fails when a project under toolchains has no README                              |
| [`dagger generate --generator=dagger-generate/config -y`](cmd/generate/config.go#L60)          | records the workspace's modules, and the clients each imports, in dagger.toml    |
| [`dagger generate --generator=dagger-generate/engine -y`](cmd/generate/engine.go#L73)          | pins every Dagger CLI and engine the workspace names to one release              |
| [`dagger generate --generator=dagger-generate/toolchains -y`](cmd/generate/toolchains.go#L109) | rewrites each toolchain module from its toolchain.yaml and the current templates |

<!-- END running -->
