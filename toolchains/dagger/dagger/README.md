# dagger/dagger

<!-- BEGIN modules -->

| Module            | Path                           | What it is                                                                                                                                                                                                                    |
| :---------------- | :----------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `dagger-generate` | [`cmd/generate`](cmd/generate) | A Dagger module that writes Dagger modules                                                                                                                                                                                    |
| `dagger-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's Dagger modules: their names, their projects' READMEs, the frameworks their toolchain records name, no empty directories, and that no two generators claim the same part of a file |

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
```

`toolchain` writes two files: the module's `toolchain.yaml`, what it was asked
for and what it found, and its `env.yaml`, the versions it resolved. For
`--branch`, it also adds the project's `git/git` Transformer, which moves the
pin along the branch rather than to the newest tag. The rest follows from them,
each from the generator that owns it: `dagger-generate/toolchains` writes the
module from its record, with the `dagger-module.toml`, `go.mod` and README a new
module starts from; `dagger-generate/config` records it in `dagger.toml`;
`go-sdk/generate` writes its SDK code; and its own generator writes its
bindings, or for an npm CLI, its lockfile.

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
| `--environment`       | Environment variables the CLI runs with, each `KEY=VALUE`, such as one that turns off its check for a newer release                                |

## dagger.toml

`dagger-generate/config` writes `dagger.toml`'s modules and clients, so nobody
does by hand. A module is a directory with a `dagger-module.toml`, which names
it. Its clients are the modules its hand-written Go imports from
`internal/dagger/clients/`. Config writes a scope `dagger.toml` lacks, with the
clients its module imports, as text, since a new module's code imports clients
before any is recorded; removes one whose directory is gone; and adds and
removes a recorded module's clients through Dagger's `Workspace` API
(`withClient`, `withoutClient`, `withoutModule`), the calls the `dagger` CLI
makes, with no CLI in between. It writes every scope in one order, formatted
with taplo. It writes `dagger.toml` and removes client directories, and nothing
else: the generated code is `go-sdk/generate`'s. The SDK and the module settings
stay as written. Its stale check fails when `dagger.toml` drifts from the code.

Config also removes every client directory no recorded client generates, so a
client dropped from `dagger.toml` by hand is caught by the same stale check.

A new client follows from its import, too: write the import,
`dagger/<module>/internal/dagger/clients/<client>`, and `transform reconcile`
records the client in `dagger.toml`, then `go-sdk/generate` writes its package.
Config reads only a file's imports, so it needs no package to exist yet.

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
version: v1.0.0-beta.32 # kpt-set: ${dagger.toml}
sha256: ca856b5e… # kpt-set: ${dagger.toml@linux/amd64}
engine: registry.dagger.io/engine:v1.0.0-beta.32@sha256:ac2122a6… # kpt-set: registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}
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

## Writing a module from its record

A module's `toolchain.yaml` records `toolchain`'s arguments, and what it
resolved from them that only the network can say again, such as the Wolfi
package's binary path. `dagger-generate/toolchains` writes every recorded module
from it and the current templates, so a template change reaches every module,
not only the next one. It writes what the templates own for good, the Go sources
and `.gitignore`, `toolchain.yaml` itself, rewritten from the same record, and a
`.gitattributes` that marks each of those files
`khres-written-by=dagger-generate/toolchains`, so a reviewer can tell them from
the module's hand-written files. A new module also gets what it starts from,
where it is missing: a `dagger-module.toml`, which the SDK fills in, a tidied
`go.mod` and `go.sum`, which dependency updates move, and its project's README.
It leaves `env.yaml` to the pin transformers. Its stale check fails on a module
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

<details><summary>94 library</summary>

| Function                                                                 | What it does                                                                                                                                                                                                                                                                                                                                         |
| :----------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`MainObject(name)`](pkg/daggername/daggername.go#L18)                   | Returns the name of the main object of the Dagger module named name: its name in Pascal case, as my-module gives MyModule                                                                                                                                                                                                                            |
| [`Clients(contents)`](pkg/daggertoml/daggertoml.go#L43)                  | Returns the clients the dagger.toml text in contents records, by the directory of the scope that records them, each client by its directory: the scope of every SDK, each directory cleaned, as ./toolchains/a gives toolchains/a                                                                                                                    |
| [`Modules(contents)`](pkg/daggertoml/daggertoml.go#L21)                  | Returns the workspace's own modules, by name, with each one's directory, as the dagger.toml text in contents records them                                                                                                                                                                                                                            |
| [`SDKModules(contents)`](pkg/daggertoml/daggertoml.go#L93)               | Returns the module each SDK the dagger.toml text in contents records is, by the SDK's name: go-sdk for [sdks.go] module = "go-sdk"                                                                                                                                                                                                                   |
| [`TargetVersion(config)`](pkg/daggertoml/daggertoml.go#L68)              | Returns the engine release a dagger.toml's go SDK generates modules for: the targetVersion its go SDK module sets                                                                                                                                                                                                                                    |
| [`Code(ctx, source, names, embedded)`](pkg/declared/code.go#L33)         | Returns the patterns of the files each of the generators names is built from, by its name: the Go source and manifests of its module's directory, with the SDK code generated into it, the files of embedded, the patterns workspace.Embedded returns, that its Go embeds, and what its manifest includes from elsewhere                             |
| [`Entrypoints(ctx, source)`](pkg/declared/code.go#L116)                  | Returns the patterns of the code each module of source serves its functions through: the entrypoint its manifest names, which the SDK generates from the module's code                                                                                                                                                                               |
| [`Included(dir, contents)`](pkg/declared/code.go#L158)                   | Returns the patterns the manifest contents, in dir, includes, relative to the workspace's root                                                                                                                                                                                                                                                       |
| [`ModuleCode(ctx, source, embedded)`](pkg/declared/code.go#L58)          | Returns the patterns of the files each module of the workspace is built from, by its directory, as Code does for a generator's module: what its SDK code is generated from                                                                                                                                                                           |
| [`Checks(ctx, source, artifacts)`](pkg/declared/declared.go#L84)         | Returns what each check Dagger finds in artifacts declares it reads, by its name, \<module>/\<function>, from its module's source                                                                                                                                                                                                                    |
| [`Generators(ctx, source, artifacts)`](pkg/declared/declared.go#L55)     | Returns what each generator Dagger finds in artifacts declares, by its name, \<module>/\<function>: each module's from its source, and the Go SDK's, GoSDK                                                                                                                                                                                           |
| [`Discover(ctx, dir, reads)`](pkg/discover/discover.go#L302)             | Returns, by the pattern each stands in for, the files that the Discoveries among reads find in dir, which holds the workspace's files                                                                                                                                                                                                                |
| [`Refound(f, before, after)`](pkg/discover/discover.go#L370)             | Reports whether a Discovery that f reads finds something different in before than in after, each as Discover returns it for one tree: a file that became, or stopped being, one f reads                                                                                                                                                              |
| [`Resolved(ctx, ws, f)`](pkg/discover/discover.go#L383)                  | Returns the files of ws that f reads or writes, as Source does, with what each Discovery it reads finds in place of its stand-in                                                                                                                                                                                                                     |
| [`WithDiscovered(f, found)`](pkg/discover/discover.go#L323)              | Returns f with each pattern it reads that found holds replaced by what found holds for it, as Discover returns it, and by the patterns of the files its Discovery reads to find them: a change to those, such as a kustomization removed, changes what is found                                                                                      |
| [`WithFound(f, found)`](pkg/discover/discover.go#L348)                   | Returns f with each pattern it reads that a Discovery stands in for replaced by what any of found holds for it, each as Discover returns it for one tree: the files f reads in any of those trees                                                                                                                                                    |
| [`Embedded(ctx, dir)`](pkg/discover/embeds.go#L26)                       | Returns the patterns of the files the Go packages of dir embed, each as its //go:embed names it, joined to the directory of its package                                                                                                                                                                                                              |
| [`Held(ctx, dir, reads)`](pkg/discover/held.go#L76)                      | Returns, by the pattern each stands in for, what a reader holds of the files that the Discoveries with Holds among reads find in dir, which holds the workspace's files: each file's part, by its path                                                                                                                                               |
| [`Reheld(f, before, after)`](pkg/discover/held.go#L100)                  | Reports whether a reader of f holds something different in before than in after, each as Held returns it for one tree: a file found or no longer found, or a part it holds that changed                                                                                                                                                              |
| [`Find(ctx, dir, kind)`](pkg/members/members.go#L60)                     | Returns the members of the collection kind names in dir, as its Discovery finds them                                                                                                                                                                                                                                                                 |
| [`Root(ctx, ws, f)`](pkg/members/members.go#L157)                        | Returns the keys of the members of the collection f declares a check for each member of, found in ws, sorted, and the directory of every file a member may read, with f's Reads: what Source reads a member's files from                                                                                                                             |
| [`Source(ctx, root, f, key)`](pkg/members/members.go#L178)               | Returns the files the member key of the collection f declares a check for each member of reads, from root, as Root returns it: f's Reads and the member's own                                                                                                                                                                                        |
| [`Written(ctx, f, source, among)`](pkg/ownership/conflicts.go#L51)       | Returns the files of source among which f writes, but for what yields to every other claim: each file an Exclusive output names, whole, and each a Shared one owns something of, as the file stands, a part of it                                                                                                                                    |
| [`Checks(ctx, ws, change, all)`](pkg/reconcile/checks.go#L63)            | Returns the checks of ws that change reaches, sorted, as a change wakes a generator: through what each declares it reads, or the files it is built from                                                                                                                                                                                              |
| [`Network(ctx, ws)`](pkg/reconcile/checks.go#L198)                       | Returns the checks of ws whose verdict follows the network, those whose declared Files say Network, such as one that reads a vulnerability database, sorted: what they report changes with no change here, so a run on a schedule, not a change, is what finds it changed                                                                            |
| [`Since(ws, base)`](pkg/reconcile/checks.go#L26)                         | Returns the change from base, a commit of the checkout's history such as a pull request's base, to the files of ws as they stand, its uncommitted changes among them, by git's rules, as Uncommitted counts them: a file git ignores, or an empty directory, which git cannot hold, is no change                                                     |
| [`Reconcile(ctx, ws, start, opts)`](pkg/reconcile/live.go#L27)           | Returns the change that brings what the generators of ws write up to date with start, a change to it: what the generators start reaches make, in turn, until none changes anything                                                                                                                                                                   |
| [`Reach(ctx, ws, change)`](pkg/reconcile/reach.go#L54)                   | Returns what change reaches of a reconcile of ws: the generators it wakes, as a reconcile wakes them, the modules whose code it reaches, as a generator's code is found, and the modules that use those as clients                                                                                                                                   |
| [`History(ctx, ws, commits)`](pkg/reconcile/wakes.go#L36)                | Returns what the change of each of commits woke, against its first parent, in the order of commits: the generators Reach finds and the checks Checks finds                                                                                                                                                                                           |
| [`Tally(wakes, durations)`](pkg/reconcile/wakes.go#L77)                  | Returns, in Markdown, how many of wakes woke each generator and each check, the most woken first, and the paths that woke it most often, each path counted once a commit                                                                                                                                                                             |
| [`Certificate(host, lifetime)`](pkg/selfsigned/selfsigned.go#L29)        | Returns a self-signed ECDSA P-256 certificate for host, valid for lifetime from an hour ago, so a clock a little behind accepts it, and its private key, both PEM encoded                                                                                                                                                                            |
| [`FrameworkOf(imports)`](pkg/toolchain/framework.go#L34)                 | Returns the framework a CLI's own import paths, imports, name: cobra or kingpin, or flag when they name neither                                                                                                                                                                                                                                      |
| [`FrameworkOfList(listJSON)`](pkg/toolchain/framework.go#L56)            | Returns the framework a CLI reads its commands with, from the output of go list -deps -json for its main package: what its own packages import, as golist.OwnImports reads them, named by FrameworkOf                                                                                                                                                |
| [`Marshal(r)`](pkg/toolchain/record.go#L171)                             | Returns r as YAML in the workspace's style: two spaces deep, with a sequence at its parent key's indentation                                                                                                                                                                                                                                         |
| [`Parse(contents)`](pkg/toolchain/record.go#L159)                        | Parses a record                                                                                                                                                                                                                                                                                                                                      |
| [`AssetSetter(repo, name)`](pkg/toolchain/setters.go#L10)                | Returns the setter of the tag and digest of the asset name of the latest release of repo, owner/name, as a release install pins it                                                                                                                                                                                                                   |
| [`NpmSetter(name)`](pkg/toolchain/setters.go#L25)                        | Returns the setter of the version of the npm package name, scoped or not, as an npm install pins it                                                                                                                                                                                                                                                  |
| [`SourceSetter(repo)`](pkg/toolchain/setters.go#L18)                     | Returns the setter of the tag of the Git repository at URL repo, and with ?ref/hash/string of the commit it names, as a source install pins them                                                                                                                                                                                                     |
| [`PinnedCommit(env, setter)`](pkg/workspace/digest.go#L61)               | Returns the tag and the commit that the Git setter setter pins in env, the contents of a YAML file of pins such as a module's env.yaml, written as ${setter}@sha1:${setter?ref/hash/string}: the tag a build is of, and the object ID of the commit it checks out, without its algorithm, as git and Dagger take one                                 |
| [`PinnedDigest(env, setter)`](pkg/workspace/digest.go#L45)               | Returns the tag and the digest, \<algorithm>:\<hex>, that the bare setter setter pins in env, as tag@\<algorithm>:\<hex>, as a release asset is pinned by its release and the SHA-256 of its content                                                                                                                                                 |
| [`SplitDigest(value)`](pkg/workspace/digest.go#L26)                      | Splits a pin's value, tag@\<algorithm>:\<hex>, into the tag and the digest, \<algorithm>:\<hex>, as an image or a release asset is pinned by tag and digest, and a source build by tag and commit                                                                                                                                                    |
| [`InEnv(err)`](pkg/workspace/env.go#L18)                                 | Returns err, an error reading a module's env.yaml, naming the file and the module whose it is, so an error that passes up through the modules that call this one says where to look                                                                                                                                                                  |
| [`EnvPins(env, keep, none)`](pkg/workspace/envpins.go#L26)               | Returns the packages of one kind that env, the contents of an env.yaml, pins, as a map of each package's name to the version its setter writes                                                                                                                                                                                                       |
| [`Explain(err)`](pkg/workspace/exec.go#L17)                              | Returns err with the output of the command that failed, when it is a failed exec: a tool's own message says what is wrong, where the exec error alone says only that it exited non-zero                                                                                                                                                              |
| [`Below(dir, pattern)`](pkg/workspace/files.go#L148)                     | Returns pattern, a pattern from the workspace's root, rooted at dir                                                                                                                                                                                                                                                                                  |
| [`Cleanup()`](pkg/workspace/files.go#L395)                               | Is the removal of a file that no owner writes any longer, such as a client directory dagger.toml no longer records: as COSI tears down what its owner no longer wants, a generator removes what what it owns no longer calls for                                                                                                                     |
| [`Field(keys)`](pkg/workspace/files.go#L349)                             | Is the value of the field at keys in each YAML document, which may be a block of several lines                                                                                                                                                                                                                                                       |
| [`FileSetters(file)`](pkg/workspace/files.go#L336)                       | Is the values of the setters that name file, such as ${dagger.toml} and ${dagger.toml@digest}, which the generator that derives them from the file writes                                                                                                                                                                                            |
| [`GoLayoutOf(ctx, src)`](pkg/workspace/files.go#L77)                     | Returns where the Go code of src lies, from its go.mod files, its Dagger modules' configuration and its Go files                                                                                                                                                                                                                                     |
| [`GoPackagesBelow(dirs, embedded, layout)`](pkg/workspace/files.go#L105) | Returns the patterns of what loading the Go packages of the module at each of dirs reads, as layout lays them out: GoPackages, rooted at each, with the patterns of embedded that lie below one                                                                                                                                                      |
| [`GoReplaces()`](pkg/workspace/files.go#L369)                            | Is a go.mod's held versions: each replace of a module by itself at a version, which holds it there                                                                                                                                                                                                                                                   |
| [`GoRequires()`](pkg/workspace/files.go#L363)                            | Is the versions of a go.mod's direct requirements: those not marked // indirect                                                                                                                                                                                                                                                                      |
| [`Layout()`](pkg/workspace/files.go#L355)                                | Is everything of a file that no other output owns: what a formatter writes, and the weakest claim, which yields to every other                                                                                                                                                                                                                       |
| [`Regions(names)`](pkg/workspace/files.go#L343)                          | Is the text of each region named names, or of every region without names: what lies between the HTML comments that mark its BEGIN and END, the markers included                                                                                                                                                                                      |
| [`Seed()`](pkg/workspace/files.go#L403)                                  | Is the creation of a file that is not there, such as a new module's go.mod, which its owners keep from then on                                                                                                                                                                                                                                       |
| [`SourceSetters()`](pkg/workspace/files.go#L329)                         | Is the values of the setters that name a source, such as ${<https://github.com/siderolabs/talos.git}>, which the pin transformers resolve: in a value whose template has several setters, only the part each writes                                                                                                                                  |
| [`TOMLKeys(paths)`](pkg/workspace/files.go#L385)                         | Is the values of the TOML keys at paths, each a dotted key in which an asterisk stands for any one element, such as `modules.*.source`                                                                                                                                                                                                               |
| [`Tidy()`](pkg/workspace/files.go#L376)                                  | Is all of a go.mod and go.sum that go mod tidy derives from the rest: indirect requirements and checksums                                                                                                                                                                                                                                            |
| [`BareSetter(template)`](pkg/workspace/keys.go#L52)                      | Returns the setter a template pins one value by: its one setter, alone or inside a longer value, as git=${S}, or the setter it opens with when every other setter of the template extends it, as a source build's tag and commit, ${S}@sha1:${S?ref/hash/string}, extend S                                                                           |
| [`Key(setter)`](pkg/workspace/keys.go#L24)                               | Returns the key a value pinned by the bare setter setter goes under: the setter itself, without its scheme, upper-cased, with every run of characters that are neither letters nor digits written as one underscore                                                                                                                                  |
| [`MisnamedKey(p)`](pkg/workspace/keys.go#L73)                            | Reports whether a pin's key should be Key of its setter and is not: an upper-case key whose template pins one value by a bare setter, as BareSetter reads one                                                                                                                                                                                        |
| [`Pinned(env, setter)`](pkg/workspace/keys.go#L86)                       | Returns what the bare setter setter pins in env, the contents of a YAML file of pins such as a module's env.yaml                                                                                                                                                                                                                                     |
| [`Matching(ctx, source, patterns)`](pkg/workspace/matching.go#L17)       | Returns the files of source that patterns match, which the engine matches                                                                                                                                                                                                                                                                            |
| [`DaggerModuleName(modulePath)`](pkg/workspace/module.go#L18)            | Returns the name of the Dagger module whose Go module path is modulePath, as Dagger names it, dagger/\<name>, and false for any other Go module                                                                                                                                                                                                      |
| [`ModuleDir(ctx)`](pkg/workspace/module.go#L36)                          | Returns the directory of the calling module in the workspace, such as toolchains/o/r/cmd/tool, so a module never spells its own path                                                                                                                                                                                                                 |
| [`ModuleHome(source)`](pkg/workspace/module.go#L30)                      | Returns the directory a module's source stands for: the source itself, or, for a module whose code sits in a .dagger directory beside what it builds, as a KRM function's does, the directory that holds it                                                                                                                                          |
| [`NamesSource(setter)`](pkg/workspace/names.go#L28)                      | Reports whether setter names the source its value comes from: a URL, such as <https://github.com/siderolabs/talos.git> or, for a second policy on that repository, <https://github.com/siderolabs/talos.git?next>; or an image repository whose first element is its registry's host, such as registry.k8s.io/kube-apiserver or docker.io/alpine:tag |
| [`SetterFile(setter)`](pkg/workspace/names.go#L14)                       | Returns the workspace file setter names, such as dagger.toml in ${dagger.toml@digest} or schematic.yaml in ${schematic.yaml}: a file name with an extension, before any "@" that selects part of what is derived from it                                                                                                                             |
| [`KRMIgnore(ctx, dir)`](pkg/workspace/pins.go#L139)                      | Returns dir's .krmignore, which ignores nothing when dir has none                                                                                                                                                                                                                                                                                    |
| [`ParsePins(line)`](pkg/workspace/pins.go#L94)                           | Reads one pin line, without its file: a Pin for each setter its template names, in the order it names them                                                                                                                                                                                                                                           |
| [`Pins(ctx, dir)`](pkg/workspace/pins.go#L60)                            | Returns every pin in the YAML files of dir, but those .krmignore tells the pin transformers to leave alone, such as examples that keep stale pins on purpose, read as the transformers read it                                                                                                                                                       |
| [`IsRole(dir)`](pkg/workspace/project.go#L23)                            | Reports whether dir, a directory under a project's cmd, holds a module that does a job for the project, generate, transform or validate, rather than one that builds or runs one of its tools                                                                                                                                                        |
| [`LocalModule(source)`](pkg/workspace/project.go#L47)                    | Reports whether a module source names a directory of the workspace, not a module elsewhere: a path whose first element holds no dot, as a host does, or starts with one, as ./ and .dagger do                                                                                                                                                        |
| [`Project(p)`](pkg/workspace/project.go#L30)                             | Returns the name of the project that p is, or is in, such as o/r for toolchains/o/r/cmd/tool, and false for a path in no project                                                                                                                                                                                                                     |
| [`ProjectDir(name)`](pkg/workspace/project.go#L40)                       | Returns the directory of the project named name, such as toolchains/o/r for o/r                                                                                                                                                                                                                                                                      |
| [`Within(file, dir)`](pkg/workspace/project.go#L54)                      | Reports whether file is dir or inside it; every path is inside ".", the workspace root                                                                                                                                                                                                                                                               |
| [`GoModContents(ctx, dir)`](pkg/workspace/replaces.go#L54)               | Returns the contents of each go.mod of dir, by the directory of its module                                                                                                                                                                                                                                                                           |
| [`LocalReplaces(file, contents)`](pkg/workspace/replaces.go#L38)         | Returns the directories the replace directives of the go.mod at file, holding contents, name, relative to the workspace's root                                                                                                                                                                                                                       |
| [`Replaces()`](pkg/workspace/replaces.go#L25)                            | Is a go.mod's replaces of a module of the workspace by its directory, which builds it from its source: each such directive, and a block that holds only them, with the comment above it                                                                                                                                                              |
| [`ReplacesFor(dir, mods)`](pkg/workspace/replaces.go#L74)                | Returns the workspace replaces of the module in dir: each module of the workspace it requires, or that one of those requires, in turn, by its path, with its directory relative to dir                                                                                                                                                               |
| [`WithReplaces(contents, replaces)`](pkg/workspace/replaces.go#L130)     | Returns the go.mod contents with replaces, by module path, as its workspace replaces: in one block, sorted, or on one line when there is one, as go mod tidy writes them, with their reason above, where the first of them stood, or after the requirements, and none when replaces is empty                                                         |
| [`Search(ctx, dir, pattern, globs)`](pkg/workspace/search.go#L21)        | Returns each file of dir that a glob matches with a line pattern, a regular expression, matches, and its matching lines                                                                                                                                                                                                                              |
| [`Certificate(host, lifetime, prefix)`](pkg/workspace/secret.go#L32)     | Returns a self-signed certificate for host, valid for lifetime, as selfsigned.Certificate makes it, PEM encoded, and its private key as a secret named prefix and a digest of the certificate                                                                                                                                                        |
| [`Secret(prefix, content, value)`](pkg/workspace/secret.go#L25)          | Returns value as a Dagger secret named by SecretName                                                                                                                                                                                                                                                                                                 |
| [`SecretName(prefix, content)`](pkg/workspace/secret.go#L19)             | Returns the name of the secret prefix and content name: prefix, then a digest of content, so values whose content differs never share a secret, and one value set twice in a run is one secret                                                                                                                                                       |
| [`Authored(ctx, dir, pattern)`](pkg/workspace/workspace.go#L71)          | Returns the files in dir matching pattern that no generator writes: the ones a formatter or linter should look at                                                                                                                                                                                                                                    |
| [`AuthoredYAML(ctx, dir)`](pkg/workspace/workspace.go#L85)               | Returns the YAML files of dir that no generator writes, the .yaml files and then the .yml                                                                                                                                                                                                                                                            |
| [`Each(ctx, mods, fn)`](pkg/workspace/workspace.go#L188)                 | Runs fn in every module at once and reports every failure, each prefixed with its module, not just the first                                                                                                                                                                                                                                         |
| [`EachChange(ctx, src, mods, fn)`](pkg/workspace/workspace.go#L197)      | Computes fn's changeset in every module at once, and returns them merged onto src, or every failure: fn's own, or its changeset's                                                                                                                                                                                                                    |
| [`Generated(attrs)`](pkg/workspace/workspace.go#L99)                     | Returns the patterns a .gitattributes file marks linguist-generated (set, or set to true)                                                                                                                                                                                                                                                            |
| [`GoModules(ctx, src)`](pkg/workspace/workspace.go#L138)                 | Lists the Go modules in src, sorted by path                                                                                                                                                                                                                                                                                                          |
| [`Repository(source)`](pkg/workspace/workspace.go#L43)                   | Returns the files of source that a pin transformer is built from: all but any .dagger directory or node_modules directory                                                                                                                                                                                                                            |
| [`Sources(ws)`](pkg/workspace/workspace.go#L31)                          | Returns the workspace's files: everything but .git and what .gitignore ignores                                                                                                                                                                                                                                                                       |
| [`WithoutGenerated(ctx, dir)`](pkg/workspace/workspace.go#L57)           | Returns dir without the files its .gitattributes marks linguist-generated: the ones a generator writes, whose stale check, not a formatter or linter, decides whether they are right                                                                                                                                                                 |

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
`cmd/<tool>` is named `<tool>`, as its binary is, but for the Go toolchain's,
`golang`, and one in `cmd/generate`, `cmd/transform` or `cmd/validate` ends in
`-generate`, `-transform` or `-validate`. So the name follows from the path, and
the path from the name.

## Running it

<!-- BEGIN running -->

| Command                                                                                        | What it does                                                                   |
| :--------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------- |
| [`dagger call dagger-generate --help`](cmd/generate)                                           | lists the functions of `dagger-generate`                                       |
| [`dagger call dagger-validate --help`](cmd/validate)                                           | lists the functions of `dagger-validate`                                       |
| [`dagger check dagger-validate/claims`](cmd/validate/claims.go#L29)                            | fails when two generators claim the same of a file                             |
| [`dagger check dagger-validate/empty-directories`](cmd/validate/main.go#L35)                   | fails when the workspace has an empty directory                                |
| [`dagger check dagger-validate/frameworks`](cmd/validate/frameworks.go#L37)                    | fails when a toolchain record names a framework its CLI does not use           |
| [`dagger check dagger-validate/module-names`](cmd/validate/layout.go#L62)                      | fails when a module is not named for its directory                             |
| [`dagger check dagger-validate/project-readmes`](cmd/validate/layout.go#L32)                   | fails when a project under toolchains has no README                            |
| [`dagger generate --generator=dagger-generate/config -y`](cmd/generate/config.go#L77)          | records the workspace's modules, and the clients each imports, in dagger.toml  |
| [`dagger generate --generator=dagger-generate/engine -y`](cmd/generate/engine.go#L88)          | pins every Dagger CLI and engine the workspace names to one release            |
| [`dagger generate --generator=dagger-generate/modules -y`](cmd/generate/modules.go#L52)        | writes the go.mod and go.sum of each hand-written module that has none         |
| [`dagger generate --generator=dagger-generate/toolchains -y`](cmd/generate/toolchains.go#L147) | writes each toolchain module from its toolchain.yaml and the current templates |

<!-- END running -->
