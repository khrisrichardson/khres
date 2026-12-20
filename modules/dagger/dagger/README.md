# dagger/dagger

<!-- BEGIN modules -->

| Module            | Path                           | What it is                                                                                                                                                                                               |
| :---------------- | :----------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `dagger-generate` | [`cmd/generate`](cmd/generate) | A Dagger module that writes Dagger modules                                                                                                                                                               |
| `dagger-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's Dagger modules: their names, the frameworks their tool modules' records name, no empty directories, and that no two generators claim the same part of a file |

<!-- END modules -->

`dagger-generate` writes Dagger modules for this repository, and the
`dagger.toml` that records them. Its `tool` function turns a CLI into a tool
module. By default, the module installs a Go CLI the first way that qualifies:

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
  Any other CLI is flag-based, and gets `run`, `check` and `changes` instead.
- Every Wolfi package its `env.yaml` pins, so a CLI that runs another program,
  such as `git`, gets it from one pin there.
- `pinned`, which returns the version it pins, so a module that must build
  against the same one reads it there rather than pinning it again.
- For a new project, a README saying what the tool is, where it comes from and
  how the module installs it. Say there what the tool is for here; a project
  that already has a README keeps it.

```bash
dagger call dagger-generate tool --repo=github.com/example/tool \
	--pkg=cmd/tool -y
```

`tool` writes two files: the module's `tool.yaml`, what it was asked for and
what it found, and its `env.yaml`, the versions it resolved. For `--branch`, it
also adds the project's `git/git` Transformer, which moves the pin along the
branch rather than to the newest tag. The rest follows from them, each from the
generator that owns it: `dagger-generate/tools` writes the module from its
record, with the `dagger-module.toml`, `go.mod` and README a new module starts
from; `dagger-generate/config` records it in `dagger.toml`; `go-sdk/generate`
writes its SDK code; and its own generator writes its bindings, or for an npm
CLI, its lockfile.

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
`dagger/<module>/internal/dagger/clients/<client>`, and `reconcile workspace`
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
telemetry; set it in your own shell to do the same. The tool modules turn off
their own checks for a newer release where they make one: syft's and grype's
through the `env` of their `tool.yaml`, and npm's through
`--no-update-notifier`.

## Writing a module from its record

A module's `tool.yaml` records `tool`'s arguments, and what it resolved from
them that only the network can say again, such as the Wolfi package's binary
path. `dagger-generate/tools` writes every recorded module from it and the
current templates, so a template change reaches every module, not only the next
one. It writes what the templates own for good, the Go sources and `.gitignore`,
the layout of `tool.yaml` itself, rewritten from the same record, and a
`.gitattributes` that marks each of those files `linguist-generated`, so a
reviewer can tell them from the module's hand-written files. A new module also
gets what it starts from, where it is missing: a `dagger-module.toml`, which the
SDK fills in, a tidied `go.mod` and `go.sum`, which dependency updates move, and
its project's README. It leaves `env.yaml` to the pin transformers. Its stale
check fails on a module that drifted from its templates.

A module reads what its `env.yaml` pins from Go, not from the file when it runs.
`dagger-generate/pins` writes a `pins.gen.go` beside each Go module's
`env.yaml`: what each setter writes, the tag and digest or commit of each that
pins one, and the Wolfi packages, as apk add takes them. The module's `Pinned()`
and its install read them through `pinned`, `pinnedDigest`, `pinnedCommit` and
`wolfiPackages`, so it imports no package to read its own pins. The pin
transformers move `env.yaml`, and the same reconcile writes `pins.gen.go` again;
its stale check fails on a pin that moved without it. A depguard rule in
`.golangci.yml` holds every other module to that: only a check, a pin
transformer, this module's generator, and a module that reads another `env.yaml`
than its own import the pins package.

A record's framework can go stale without a template change: a later release of
the CLI may move to another one, and the version a module installs can move
without `tool` writing it again. `dagger-validate/frameworks` reads the CLI's
imports again at the version `env.yaml` pins, as `tool` did, and fails on a
record that names another framework. The record model and that rule live in
[`pkg/cli`](pkg/cli), which both modules import.

The record nests as the domain does: the CLI, the framework it reads its
commands with, and how the module installs it. A framework and an install form
each hold only the fields that apply to them: a depth only for a command tree,
and a package and binary path only for a Wolfi install. So a record cannot hold
a field its form ignores, and a record that names two forms, or none, fails. A
source install can also raise a Go module the build requires to a least version,
with `floors`. The CLI can name the files the project's own build writes for its
code to embed, with `files`, in which `{tag}`, `{commit}` and `{commit:8}` stand
for the pinned tag and the commit it names. A build from source writes them
first, and they stay in the record while the CLI installs from a release.

The form `tool` chooses can go stale too. `dagger-generate/installs` reads the
network, so the weekly upgrade's reconcile runs it. It chooses the form again at
the release `env.yaml` pins, for each module whose record doesn't mark the form
`named`. `tool` marks it so when it is asked for a form by `--install`. Installs
holds a prebuilt form to one more test: a Wolfi package or release asset whose
binary reaches a vulnerability that a tagged release fixes doesn't qualify, as
`vuln-validate`'s `fixes` finds them. The module then builds from source, with
`floors` raising each module those fixes name, and `env.yaml` says why above its
pin. Once the prebuilt form qualifies again it comes first, so the module goes
back to it, and the floors and the reason go with the source pin. Installs owns
the record's `install` field and which pins `env.yaml` holds, as `pins.PinLines`
grants: it may add or drop a pin, but the pin transformers own the value of
every pin it keeps:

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

## Library

<!-- BEGIN library -->

| Package                                                                        | What it does                                                                                                                                                                                                                                                                                                                                                                       | Plain Go |
| :----------------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/argument`](pkg/argument)                                                 | Says where a tool module mounts a Dagger File, Directory or Secret it passes to its CLI, and how it passes the path: so a caller hands the CLI the value itself, identified by its content, rather than a path it must first arrange to exist in the CLI's container                                                                                                               | yes      |
| [`pkg/certificate`](pkg/certificate)                                           | Makes the TLS certificates a run serves with, as Dagger values: each signs itself, so a client trusts the one certificate it is handed and nothing else, and none outlives the run it was made for                                                                                                                                                                                 | no       |
| [`pkg/cli`](pkg/cli)                                                           | Reads and writes the record of how dagger-generate wrote a tool module, its tool.yaml, and says which command-line framework a CLI reads its commands with                                                                                                                                                                                                                         | yes      |
| [`pkg/collection`](pkg/collection)                                             | Finds the items of a collection a declaration.Files declares a check for each item of, such as the Go modules of the workspace or their tests, and resolves the sources of the root and of each item                                                                                                                                                                               | no       |
| [`pkg/dagger/compatibility`](pkg/dagger/compatibility)                         | Compares the interfaces of a workspace's Dagger modules, as Dagger's type definitions give them, and reports each change a caller of the older interface could break on: a removed or renamed module, object, function, field, argument or enum value; a changed argument, field or return type; an optional argument made required, or a new required argument; a changed default | yes      |
| [`pkg/dagger/module`](pkg/dagger/module)                                       | Reads the identity of the Dagger module a function runs in, for a first-party check's receipt, which names the check's own code as the version of what judged, as the outcome package's convention says                                                                                                                                                                            | no       |
| [`pkg/dagger/name`](pkg/dagger/name)                                           | Derives the names Dagger gives a module's parts from the module's own name                                                                                                                                                                                                                                                                                                         | yes      |
| [`pkg/dagger/skip`](pkg/dagger/skip)                                           | Reads the functions a workspace's configuration skips: the check.skip, generate.skip and up.skip patterns of each module's entry in dagger.toml                                                                                                                                                                                                                                    | no       |
| [`pkg/dagger/toml`](pkg/dagger/toml)                                           | Reads what a workspace's dagger.toml records                                                                                                                                                                                                                                                                                                                                       | yes      |
| [`pkg/declaration`](pkg/declaration)                                           | Declares what a check or generator of this workspace's Dagger modules reads and writes: its Files, the outputs it writes whole or shares, and the parts of a shared file it owns                                                                                                                                                                                                   | no       |
| [`pkg/declaration/model`](pkg/declaration/model)                               | Declares, with no Dagger in it, what a check or generator of this workspace's Dagger modules reads and writes: its Files, the outputs it writes whole or shares, and the parts of a shared file it owns                                                                                                                                                                            | yes      |
| [`pkg/discovery`](pkg/discovery)                                               | Finds what each stand-in a Files reads stands for                                                                                                                                                                                                                                                                                                                                  | yes      |
| [`pkg/discovery/directory`](pkg/discovery/directory)                           | Adapts the discovery package to Dagger, so the engine's model of discovery reads Dagger's trees without importing Dagger itself: Resolved reads the workspace through a Files with what each Discovery it reads finds in place of its stand-in, each Discovery reading Dagger's Directory through tree/directory                                                                   | no       |
| [`pkg/git/attributes`](pkg/git/attributes)                                     | Reads which files a workspace's .gitattributes marks linguist-generated: the ones a generator writes, whose stale check, not a formatter or linter, decides whether they are right                                                                                                                                                                                                 | yes      |
| [`pkg/git/attributes/directory`](pkg/git/attributes/directory)                 | Reads which files of a Dagger Directory its .gitattributes marks linguist-generated, as the attributes package reads a tree.Tree, so a Dagger function can filter them out of the Directory it passes on                                                                                                                                                                           | no       |
| [`pkg/outcome`](pkg/outcome)                                                   | Judges how a check ended from its receipt, a SARIF 2.1.0 run, and carries the receipt to whoever reads the check's result                                                                                                                                                                                                                                                          | yes      |
| [`pkg/ownership`](pkg/ownership)                                               | Holds the generators of a workspace to what each declares it writes: what a generator changes beyond its declared outputs, and which files, or parts of files, two generators both own: a conflict                                                                                                                                                                                 | yes      |
| [`pkg/ownership/declarations`](pkg/ownership/declarations)                     | Finds what each generator of the workspace declares it reads and writes: the Files each module's source declares, and, for the generator of an SDK, which is Dagger's and so has no source to declare it, what RegisterBuiltin registers for the SDK                                                                                                                               | yes      |
| [`pkg/ownership/declarations/directory`](pkg/ownership/declarations/directory) | Adapts the declarations package to Dagger, so the engine's reading of what each generator and check declares reads Dagger's trees without importing Dagger itself: each function lists what Dagger finds in the workspace's artifacts, reads a Dagger Directory through tree/directory, and asks the declarations package                                                          | no       |
| [`pkg/ownership/hold`](pkg/ownership/hold)                                     | Holds a generator to what it declares it writes, as it runs: a generator defers Changes first, so it refuses a change outside its declarations however it runs, under a reconcile or a plain dagger generate                                                                                                                                                                       | no       |
| [`pkg/reconcile`](pkg/reconcile)                                               | Brings what generators write up to date with a change to the workspace, as COSI's controllers reconcile resources: a change wakes each generator that reads what it changed, or whose code it changed; the changes those make wake the next, until no generator changes anything                                                                                                   | yes      |
| [`pkg/reconcile/workspace`](pkg/reconcile/workspace)                           | Runs a reconcile on a Dagger workspace: it implements the planner's State over the workspace, its generators and their changesets, and plans the checks a change reaches, what it reaches of a reconcile, and what the changes of the Git history woke                                                                                                                             | no       |
| [`pkg/secret`](pkg/secret)                                                     | Names the Dagger secrets a run sets by what they hold, so values whose content differs never share a secret, and one value set twice in a run is one secret                                                                                                                                                                                                                        | no       |
| [`pkg/sources`](pkg/sources)                                                   | Reads and writes a module's sources.yaml: the sources of what the module runs with, each named by its Package URL (purl, ECMA-427) and no version, and the upgrade policy it follows for a source where that is not the source's default                                                                                                                                           | yes      |
| [`pkg/tree`](pkg/tree)                                                         | Defines what the engine's model reads of a file tree and of a change to one, with no Dagger in it: the model is plain Go over these ports, and tree/directory adapts Dagger's Directory and Changeset to them                                                                                                                                                                      | yes      |
| [`pkg/tree/directory`](pkg/tree/directory)                                     | Adapts Dagger's Directory and Changeset to the tree package's ports, so the engine's model reads Dagger's trees without importing Dagger itself                                                                                                                                                                                                                                    | no       |
| [`pkg/tree/treetest`](pkg/tree/treetest)                                       | Holds every implementation of the tree package's ports to the same results, so a tree held in memory can stand in for Dagger's in a test only as far as the two agree                                                                                                                                                                                                              | yes      |
| [`pkg/workspace`](pkg/workspace)                                               | Reads this workspace for the engine: which files are its sources, and which of those a pin transformer is built from                                                                                                                                                                                                                                                               | no       |

<details><summary>pkg/cli</summary>

Package cli reads and writes the record of how dagger-generate wrote a tool
module, its tool.yaml, and says which command-line framework a CLI reads its
commands with. dagger-generate writes a module from its record, which keeps what
dagger-generate resolved, so that whether it still holds at the version env.yaml
pins can be checked again.

</details>

<details><summary>pkg/collection</summary>

Package collection finds the items of a collection a declaration.Files declares
a check for each item of, such as the Go modules of the workspace or their
tests, and resolves the sources of the root and of each item. Each collection is
a discovery.Discovery with Items, which the package that owns it registers; this
package looks it up by its name.

It rests on workspace, discovery, discovery/directory and tree/directory.

</details>

<details><summary>pkg/dagger/compatibility</summary>

Package compatibility compares the interfaces of a workspace's Dagger modules,
as Dagger's type definitions give them, and reports each change a caller of the
older interface could break on: a removed or renamed module, object, function,
field, argument or enum value; a changed argument, field or return type; an
optional argument made required, or a new required argument; a changed default.

A change is classed as GraphQL schema checkers class one, since a module's
interface is served as GraphQL: an argument may become optional and a result
non-null, but not the other way round. Unlike them, a changed default is a
break, unless a setter wrote it: Compare asks its caller which defaults a setter
moved.

It rests on the standard library alone: its caller reads the interfaces, as
Dagger's type definitions give them.

</details>

<details><summary>pkg/dagger/module</summary>

Package module reads the identity of the Dagger module a function runs in, for a
first-party check's receipt, which names the check's own code as the version of
what judged, as the outcome package's convention says.

It rests on Dagger's CurrentModule.

</details>

<details><summary>pkg/dagger/name</summary>

Package name derives the names Dagger gives a module's parts from the module's
own name.

It is its own package, apart from workspace, so only a module that derives a
name requires the case-conversion library Dagger derives it with.

</details>

<details><summary>pkg/dagger/skip</summary>

Package skip reads the functions a workspace's configuration skips: the
check.skip, generate.skip and up.skip patterns of each module's entry in
dagger.toml. Dagger removes what they match from every list of artifacts it
returns, so this is how one reads them: a module's documentation lists its
functions whatever a workspace skips, and a skip that names no function, which
removes nothing, fails.

Each pattern names one function of its module's main object, by name, not a
glob, or a path below one, such as pins/stale, a generator's stale check: a glob
could match functions of any kind, and a module's type definitions do not say
which are checks, so only a name says exactly what a skip removes. Below a
function, Dagger alone resolves the path. Dagger neither lists skipped artifacts
nor reports a pattern that matches nothing (dagger/dagger#15629); Skipped is
removed once it does both.

It rests on dagger/toml and dagger/name.

</details>

<details><summary>pkg/declaration</summary>

Package declaration declares what a check or generator of this workspace's
Dagger modules reads and writes: its Files, the outputs it writes whole or
shares, and the parts of a shared file it owns. It is the model package's
declaration with the methods that read the workspace through Dagger: the Files a
module declares are the model's, and each name of the model a declaration calls
is here too, so a module declares its files through this package alone.

It imports no other package of this workspace but the model, so a module that
declares its files builds against nothing of the engine's reading of the
workspace.

</details>

<details><summary>pkg/declaration/model</summary>

Package model declares, with no Dagger in it, what a check or generator of this
workspace's Dagger modules reads and writes: its Files, the outputs it writes
whole or shares, and the parts of a shared file it owns. It holds the registry
of those kinds of part, in which the package that owns a format registers its
own, with RegisterPart.

It imports no Dagger SDK and no other package of this workspace, so what reads a
declaration, such as the model of ownership and the planner, runs and is tested
without Dagger.

</details>

<details><summary>pkg/discovery</summary>

Package discovery finds what each stand-in a Files reads stands for. Each
stand-in is registered by the package that owns its concept, and the engine
registers none. Resolve finds what a Files reads in place of each stand-in it
reads. A collection, whose items are each a check of their own, is a Discovery
too, registered the same way by the package that owns it, and Collection returns
it by its name.

It is the engine's model of discovery, with no Dagger in it: each Discovery
reads a tree.Tree, and discovery/directory adapts it to Dagger's Workspace.

It rests on tree and workspace alone.

</details>

<details><summary>pkg/discovery/directory</summary>

Package directory adapts the discovery package to Dagger, so the engine's model
of discovery reads Dagger's trees without importing Dagger itself: Resolved
reads the workspace through a Files with what each Discovery it reads finds in
place of its stand-in, each Discovery reading Dagger's Directory through
tree/directory.

It rests on discovery, tree, tree/directory and workspace.

</details>

<details><summary>pkg/git/attributes</summary>

Package attributes reads which files a workspace's .gitattributes marks
linguist-generated: the ones a generator writes, whose stale check, not a
formatter or linter, decides whether they are right. The same list tells GitHub
to collapse them in reviews, so there is one list.

It rests on tree and the declaration model; its directory package reads a Dagger
Directory the same way.

</details>

<details><summary>pkg/git/attributes/directory</summary>

Package directory reads which files of a Dagger Directory its .gitattributes
marks linguist-generated, as the attributes package reads a tree.Tree, so a
Dagger function can filter them out of the Directory it passes on.

It rests on attributes and the declaration model.

</details>

<details><summary>pkg/outcome</summary>

Package outcome judges how a check ended from its receipt, a SARIF 2.1.0 run,
and carries the receipt to whoever reads the check's result.

A check ends in one of three outcomes, and the run alone decides which: clean, a
successful execution that examined at least one input and found nothing;
findings, a successful execution with results; and could not run, anything else.
A run that examined nothing, or whose tool names no version, could not run,
since a pass from it would say nothing. Both findings and could not run block;
only the run tells them apart.

Results follow SARIF's own distinction (§3.14.23): an empty list says the tool
found nothing, and none at all, null, says what it found could not be
determined. So a clean run's results are an empty list, and a run without them
could not run, unless Unparsed says its tool reported findings in output no
parser reads: that run is findings whose count is unknown, never a count of
lines, which is not one of findings.

The receipt is SARIF's own run object, with one invocation: its tool's driver
names the tool and its version, its invocation says whether it executed
successfully, with what exit code and, when it did not, why, as a tool execution
notification; its artifacts are the inputs it examined; and its results are what
it found. A tool that cannot say what it read lists the inputs its check
declared.

A first-party check, one that runs no tool but its own module's code, names
itself as the driver, its module and function, and gives as its version the
digest of its module's source as Dagger loaded it, which changes whenever the
code that judges does. Its version is never waived, and never a build's
"(devel)", which names nothing. Dagger tells a module pinned by a Git commit
from a local load only by reading the whole checkout, so the digest serves both.

A check returns Err, whose error carries the run for both blocking outcomes, and
calls Record, which leaves its small form in the trace for a clean one too. Two
rules hold for every check that keeps a receipt:

- A guard's error path is never a pass. A check that cannot read what it judges,
  as when its tool fails to start or its output does not parse, ends could not
  run, never clean.
- The judge does not come from the judged change. What decides a check, its
  permissions, allow lists and switches, is read from the protected base, never
  from the tree it judges, which could grant itself.

</details>

<details><summary>pkg/ownership</summary>

Package ownership holds the generators of a workspace to what each declares it
writes: what a generator changes beyond its declared outputs, and which files,
or parts of files, two generators both own: a conflict.

It rests on declaration and tree, and imports no Dagger: tree/directory adapts
Dagger's Changeset for a caller that has one.

</details>

<details><summary>pkg/ownership/declarations</summary>

Package declarations finds what each generator of the workspace declares it
reads and writes: the Files each module's source declares, and, for the
generator of an SDK, which is Dagger's and so has no source to declare it, what
RegisterBuiltin registers for the SDK. It finds too what each module is built
from, as the SDKs RegisterBuiltin registers say. It reads the workspace through
a tree.Tree, with no Dagger in it; its directory package reads a Dagger
Directory, and the functions Dagger lists, through it.

It calls a Part constructor a declaration names by the registration the
declaration model holds, takes an SDK from its own registry, and finds each
stand-in an SDK's code names through the discovery package's, so it rests on no
package that owns a kind of part, a stand-in or an SDK's language: a process
that reads declarations imports each such package, which registers its own, the
declaration package that a module declares its files through among them.

</details>

<details><summary>pkg/ownership/declarations/directory</summary>

Package directory adapts the declarations package to Dagger, so the engine's
reading of what each generator and check declares reads Dagger's trees without
importing Dagger itself: each function lists what Dagger finds in the
workspace's artifacts, reads a Dagger Directory through tree/directory, and asks
the declarations package.

It imports the declaration package, whose init registers the Part constructors a
module's declaration calls, so a process that reads the declarations through it
has them.

It rests on declaration, declarations, ownership, tree and tree/directory.

</details>

<details><summary>pkg/reconcile</summary>

Package reconcile brings what generators write up to date with a change to the
workspace, as COSI's controllers reconcile resources: a change wakes each
generator that reads what it changed, or whose code it changed; the changes
those make wake the next, until no generator changes anything.

The generators declare what they read and write, in their model.Files, so the
order they run in follows from the declarations rather than from a list: a
generator that writes a file another reads, or is built from, runs first, since
the other's output depends on it. Generators of which none writes for another
run at once, each against the workspace as it stands, and their changes apply in
turn; should two change the same file, the later runs again on the result, so a
reconcile settles where running them one at a time would.

It imports no Dagger SDK: it runs generators through a State, which an adapter
implements over a workspace that runs them.

A generator that fails, as one may on a workspace another has yet to bring up to
date, runs again when a change wakes it, as a controller is queued again; the
reconcile fails only for a generator whose last run failed. A change a
generator's declaration does not allow fails it at once.

</details>

<details><summary>pkg/sources</summary>

Package sources reads and writes a module's sources.yaml: the sources of what
the module runs with, each named by its Package URL (purl, ECMA-427) and no
version, and the upgrade policy it follows for a source where that is not the
source's default. A version is what a lock holds, and a policy's constraint is
what its Transformer holds, so neither is here.

A generated tool module's own CLI is not among them: its tool.yaml names that
source by how it installs the CLI, as Record.Source returns it.

It also reads and writes the lock beside them, sources.lock.yaml: the version of
every source the module runs with, its own CLI included, and the digest that
fixes what each version is.

</details>

<details><summary>pkg/tree</summary>

Package tree defines what the engine's model reads of a file tree and of a
change to one, with no Dagger in it: the model is plain Go over these ports, and
tree/directory adapts Dagger's Directory and Changeset to them.

FS and Diff implement the ports once, over io/fs: os.DirFS reads the host's
files, and Files holds a tree in memory, for tests and for any caller with the
files at hand. They match paths with moby/patternmatcher, which Dagger's own
matcher is forked from, matching each path as Dagger's Directory.glob does.
treetest holds every implementation to the same results.

</details>

<details><summary>pkg/tree/directory</summary>

Package directory adapts Dagger's Directory and Changeset to the tree package's
ports, so the engine's model reads Dagger's trees without importing Dagger
itself.

It rests on tree.

</details>

<details><summary>pkg/tree/treetest</summary>

Package treetest holds every implementation of the tree package's ports to the
same results, so a tree held in memory can stand in for Dagger's in a test only
as far as the two agree. Run it against each implementation.

It rests on tree.

</details>

<details><summary>pkg/workspace</summary>

Package workspace reads this workspace for the engine: which files are its
sources, and which of those a pin transformer is built from.

It is a Go package, not a Dagger module, so a function can pass it a callback.
Its types are the core API's, which every module's unified client bindings
alias.

</details>

<!-- END library -->

## No empty directories

`dagger-validate/empty-directories` fails when the workspace has an empty
directory. Dagger's cache keys a directory by its whole tree, empty directories
included, but git stores none. A checkout holding one is therefore a different
input from every clone of the same commit, and a clone re-runs every check that
reads the workspace, though every file matches.

## Running it

<!-- BEGIN running -->

| Command                                                                                   | What it does                                                                  |
| :---------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------- |
| [`dagger call dagger-generate --help`](cmd/generate)                                      | lists the functions of `dagger-generate`                                      |
| [`dagger call dagger-validate --help`](cmd/validate)                                      | lists the functions of `dagger-validate`                                      |
| [`dagger check dagger-validate/empty-directories`](cmd/validate/main.go#L34)              | fails when the workspace has an empty directory                               |
| [`dagger check dagger-validate/frameworks`](cmd/validate/frameworks.go#L39)               | fails when a tool module's record names a framework its CLI does not use      |
| [`dagger check dagger-validate/skips`](cmd/validate/skips.go#L28)                         | fails when a skip in dagger.toml names no function of its module              |
| [`dagger generate --generator=dagger-generate/config -y`](cmd/generate/config.go#L82)     | records the workspace's modules, and the clients each imports, in dagger.toml |
| [`dagger generate --generator=dagger-generate/engine -y`](cmd/generate/engine.go#L92)     | pins every Dagger CLI and engine the workspace names to one release           |
| [`dagger generate --generator=dagger-generate/installs -y`](cmd/generate/installs.go#L78) | chooses again how each tool module installs its CLI                           |
| [`dagger generate --generator=dagger-generate/lock -y`](cmd/generate/lock.go#L58)         | writes each module's sources.lock.yaml from its env.yaml                      |
| [`dagger generate --generator=dagger-generate/modules -y`](cmd/generate/modules.go#L55)   | writes the go.mod and go.sum of each hand-written module that has none        |
| [`dagger generate --generator=dagger-generate/pins -y`](cmd/generate/pins.go#L62)         | writes each module's pins as Go, from its env.yaml                            |
| [`dagger generate --generator=dagger-generate/sources -y`](cmd/generate/sources.go#L57)   | writes each module's sources.yaml from its env.yaml                           |
| [`dagger generate --generator=dagger-generate/tools -y`](cmd/generate/tools.go#L190)      | writes each tool module from its tool.yaml and the current templates          |

<!-- END running -->
