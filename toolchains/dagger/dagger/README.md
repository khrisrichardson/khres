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
dagger call dagger-generate toolchain --repo=github.com/example/tool \
	--pkg=cmd/tool -y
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
and `.gitignore`, the layout of `toolchain.yaml` itself, rewritten from the same
record, and a `.gitattributes` that marks each of those files
`linguist-generated`, so a reviewer can tell them from the module's hand-written
files. A new module also gets what it starts from, where it is missing: a
`dagger-module.toml`, which the SDK fills in, a tidied `go.mod` and `go.sum`,
which dependency updates move, and its project's README. It leaves `env.yaml` to
the pin transformers. Its stale check fails on a module that drifted from its
templates.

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
a field its form ignores, and a record that names two forms, or none, fails. A
source install can also raise a Go module the build requires to a least version,
with `floors`. The CLI can name the files the project's own build writes for its
code to embed, with `files`, in which `{tag}`, `{commit}` and `{commit:8}` stand
for the pinned tag and the commit it names. A build from source writes them
first, and they stay in the record while the CLI installs from a release.

The form `toolchain` chooses can go stale too. `dagger-generate/installs` reads
the network, so the weekly upgrade's reconcile runs it. It chooses the form
again at the release `env.yaml` pins, for each module whose record doesn't mark
the form `named`. `toolchain` marks it so when it is asked for a form by
`--install`. Installs holds a prebuilt form to one more test: a Wolfi package or
release asset whose binary reaches a vulnerability that a tagged release fixes
doesn't qualify, as `vuln-validate`'s `fixes` finds them. The module then builds
from source, with `floors` raising each module those fixes name, and `env.yaml`
says why above its pin. Once the prebuilt form qualifies again it comes first,
so the module goes back to it, and the floors and the reason go with the source
pin. Installs owns the record's `install` field and which pins `env.yaml` holds,
as `workspace.PinLines` grants: it may add or drop a pin, but the pin
transformers own the value of every pin it keeps:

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

| Package                                                    | What it does                                                                                                                                                                                                                                                                          | Plain Go |
| :--------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | :------- |
| [`pkg/certificate/selfsigned`](pkg/certificate/selfsigned) | Makes the TLS certificates a run serves with: each signs itself, so a client trusts the one certificate it is handed and nothing else, and none outlives the run it was made for                                                                                                      | yes      |
| [`pkg/dagger/name`](pkg/dagger/name)                       | Derives the names Dagger gives a module's parts from the module's own name                                                                                                                                                                                                            | yes      |
| [`pkg/dagger/toml`](pkg/dagger/toml)                       | Reads what a workspace's dagger.toml records                                                                                                                                                                                                                                          | no       |
| [`pkg/declared`](pkg/declared)                             | Finds what each generator of the workspace declares it reads and writes: the workspace.Files each module's source declares, and, for the generator of the Go SDK, which is Dagger's, GoSDK                                                                                            | no       |
| [`pkg/discover`](pkg/discover)                             | Finds what each of workspace's stand-ins stands for: the files Go packages embed, the files kustomizations reference, the files of the Go modules, the cluster templates, the Talos fleets, the pinned YAML files and the shell scripts                                               | no       |
| [`pkg/issue`](pkg/issue)                                   | Orders issues by the blockers each one declares, on any forge                                                                                                                                                                                                                         | yes      |
| [`pkg/members`](pkg/members)                               | Finds the members of a collection a workspace.Files declares a check for each member of, such as the Go modules of the workspace or their tests, and resolves the sources of the root and of each member                                                                              | no       |
| [`pkg/ownership`](pkg/ownership)                           | Holds the generators of a workspace to what each declares it writes: what a generator changes beyond its declared outputs, and which files, or parts of files, two generators both claim to write                                                                                     | no       |
| [`pkg/ratchet`](pkg/ratchet)                               | Holds a count that may only fall                                                                                                                                                                                                                                                      | yes      |
| [`pkg/reconcile`](pkg/reconcile)                           | Brings what generators write up to date with a change to the workspace, as COSI's controllers reconcile resources: a change wakes each generator that reads what it changed, or whose code it changed; the changes those make wake the next, until no generator changes anything      | no       |
| [`pkg/reference`](pkg/reference)                           | Parses and writes cross-references: a citation in code, a comment or a document of a rule, a decision, an issue or other code, in one grammar a machine can read                                                                                                                      | yes      |
| [`pkg/toolchain`](pkg/toolchain)                           | Reads and writes the record of how dagger-generate wrote a toolchain module, its toolchain.yaml, and says which command-line framework a CLI reads its commands with                                                                                                                  | yes      |
| [`pkg/tree`](pkg/tree)                                     | Defines what the engine's model reads of a file tree and of a change to one, with no Dagger in it: the model is plain Go over these ports, and tree/directory adapts Dagger's Directory and Changeset to them                                                                         | yes      |
| [`pkg/tree/directory`](pkg/tree/directory)                 | Adapts Dagger's Directory and Changeset to the tree package's ports, so the engine's model reads Dagger's trees without importing Dagger itself                                                                                                                                       | no       |
| [`pkg/tree/treetest`](pkg/tree/treetest)                   | Holds every implementation of the tree package's ports to the same results, so a tree held in memory can stand in for Dagger's in a test only as far as the two agree                                                                                                                 | yes      |
| [`pkg/workspace`](pkg/workspace)                           | Tells this workspace's Dagger modules what they share about the workspace itself: which files are its sources, which of those a generator writes, which directories are Go modules, with a way to run a step in each at once, and how its pins and their setters are read and written | no       |

<details><summary>pkg/dagger/name</summary>

Package name derives the names Dagger gives a module's parts from the module's
own name.

It is its own package, apart from workspace, so only a module that derives a
name requires the case-conversion library Dagger derives it with.

</details>

<details><summary>pkg/declared</summary>

Package declared finds what each generator of the workspace declares it reads
and writes: the workspace.Files each module's source declares, and, for the
generator of the Go SDK, which is Dagger's, GoSDK.

It is its own package, apart from workspace, since it reads dagger.toml, which
the dagger/toml package reads with the workspace package.

</details>

<details><summary>pkg/discover</summary>

Package discover finds what each of workspace's stand-ins stands for: the files
Go packages embed, the files kustomizations reference, the files of the Go
modules, the cluster templates, the Talos fleets, the pinned YAML files and the
shell scripts. Resolved reads the workspace through a Files with what it finds
in place of each stand-in the Files reads.

It rests on workspace and on the packages that parse each kind: Talos's fleets,
Omni's cluster templates, kustomize's kustomizations and pin transformers, and
krmignore. The declarations in workspace need none of them.

</details>

<details><summary>pkg/issue</summary>

Package issue orders issues by the blockers each one declares, on any forge.

An issue declares its blockers in one line of its body, in the reference grammar
of package reference:

```text
blocked-by: issue:#250, issue:github.com/owner/name#12, upstream:github.com/dagger/dagger#11072
```

A reference that leaves the repository out means the issue's own repository. The
line travels with the issue's text, so it reads the same on every forge,
whatever links the forge keeps or enforces. Order reports, across the issues it
is given, which are ready, which wait and on what, and every cycle.

</details>

<details><summary>pkg/members</summary>

Package members finds the members of a collection a workspace.Files declares a
check for each member of, such as the Go modules of the workspace or their
tests, and resolves the sources of the root and of each member.

It rests on workspace and discover.

</details>

<details><summary>pkg/ownership</summary>

Package ownership holds the generators of a workspace to what each declares it
writes: what a generator changes beyond its declared outputs, and which files,
or parts of files, two generators both claim to write.

It rests on workspace and tree, and imports no Dagger: tree/directory adapts
Dagger's Changeset for a caller that has one.

</details>

<details><summary>pkg/ratchet</summary>

Package ratchet holds a count that may only fall. A ratchet is a counter, code
that counts something in a tree such as unknown values or oversized files, and a
bound: the most the count may be. A change may lower a bound, never raise it,
and the count may never exceed it, so a backlog that can't be fixed at once can
only shrink.

Bounds are data written by one writer, Tighten, which lowers each bound to its
count; a staleness check of that writer keeps the bounds tight, so a count that
falls takes its bound with it.

A change that edits a counter is judged by the counter it brings, not the one it
replaces, and must not move that counter's bound in the same change when the two
counters disagree on the tree: otherwise a change could redefine what it is
measured by and lower the bar to pass, or be measured by the old counter and
fail every change after it.

</details>

<details><summary>pkg/reconcile</summary>

Package reconcile brings what generators write up to date with a change to the
workspace, as COSI's controllers reconcile resources: a change wakes each
generator that reads what it changed, or whose code it changed; the changes
those make wake the next, until no generator changes anything.

The generators declare what they read and write, in the workspace.Files package
declared finds, so the order they run in follows from the declarations rather
than from a list: a generator that writes a file another reads, or is built
from, runs first, since the other's output depends on it. Generators of which
none writes for another run at once, each against the workspace as it stands,
and their changes apply in turn; should two change the same file, the later runs
again on the result, so a reconcile settles where running them one at a time
would.

A generator that fails, as one may on a workspace another has yet to bring up to
date, runs again when a change wakes it, as a controller is queued again; the
reconcile fails only for a generator whose last run failed. A change a
generator's declaration does not allow fails it at once.

</details>

<details><summary>pkg/reference</summary>

Package reference parses and writes cross-references: a citation in code, a
comment or a document of a rule, a decision, an issue or other code, in one
grammar a machine can read.

```text
reference = kind ":" [ repository ] [ "//" path ] [ "#" anchor ] [ "@" stamp ]
kind      = "code" | "decision" | "rule" | "issue" | "upstream"
stamp     = "sha256:" 64 hex | 14 digits "-" 12 to 64 hex
```

The repository is named, such as github.com/owner/name, or left out to mean the
repository the reference is written in, so a reference to its own repository
needs no rewrite when the repository moves; In names it. Two slashes end the
repository and start the path inside it, as go-getter, Terraform and kustomize
write a repository's subdirectory, since a repository's own path may have any
number of segments.

A decision is named, not numbered: its path is the record's name, the file name
without its number or extension, so renumbering the records moves no reference
to them.

An anchor is a stable name: a Go identifier such as Type.Method, a heading's
explicit id, or a rule's key. A line number or a section number moves when the
text around it does, so neither is an anchor. An issue has no path, and its
anchor is its tracker's stable id: a forge's number, or the slug of a tracker
kept in files, though never one cut short with a trailing dot. An upstream issue
is always another repository's, so it names the repository:

```text
code:github.com/owner/name//pkg/tree#Files.Glob
decision://releases-are-cut-weekly-from-the-commits#decision
issue:github.com/owner/name#250
issue:#2026-12-14-cache-split
upstream:github.com/dagger/dagger#11072
```

A stamp makes a reference live or evidence. A live reference ("this implements
X") carries the digest of the node it cites, and a change to that node makes it
stale. An evidence reference ("measured at Y") carries the time and commit it
was made at, in the form of a Go pseudo-version's suffix, and is frozen. A
reference with no stamp names its target alone; tooling writes the stamp, never
a person.

</details>

<details><summary>pkg/toolchain</summary>

Package toolchain reads and writes the record of how dagger-generate wrote a
toolchain module, its toolchain.yaml, and says which command-line framework a
CLI reads its commands with. dagger-generate writes a module from its record,
which keeps what dagger-generate resolved, so that whether it still holds at the
version env.yaml pins can be checked again.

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

Package workspace tells this workspace's Dagger modules what they share about
the workspace itself: which files are its sources, which of those a generator
writes, which directories are Go modules, with a way to run a step in each at
once, and how its pins and their setters are read and written.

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
| [`dagger check dagger-validate/claims`](cmd/validate/claims.go#L30)                            | fails when two generators claim the same of a file                             |
| [`dagger check dagger-validate/empty-directories`](cmd/validate/main.go#L35)                   | fails when the workspace has an empty directory                                |
| [`dagger check dagger-validate/frameworks`](cmd/validate/frameworks.go#L37)                    | fails when a toolchain record names a framework its CLI does not use           |
| [`dagger check dagger-validate/module-names`](cmd/validate/layout.go#L66)                      | fails when a module is not named for its directory                             |
| [`dagger check dagger-validate/project-readmes`](cmd/validate/layout.go#L32)                   | fails when a project under toolchains has no README                            |
| [`dagger generate --generator=dagger-generate/config -y`](cmd/generate/config.go#L77)          | records the workspace's modules, and the clients each imports, in dagger.toml  |
| [`dagger generate --generator=dagger-generate/engine -y`](cmd/generate/engine.go#L88)          | pins every Dagger CLI and engine the workspace names to one release            |
| [`dagger generate --generator=dagger-generate/installs -y`](cmd/generate/installs.go#L76)      | chooses again how each toolchain module installs its CLI                       |
| [`dagger generate --generator=dagger-generate/modules -y`](cmd/generate/modules.go#L52)        | writes the go.mod and go.sum of each hand-written module that has none         |
| [`dagger generate --generator=dagger-generate/toolchains -y`](cmd/generate/toolchains.go#L168) | writes each toolchain module from its toolchain.yaml and the current templates |

<!-- END running -->
