# dagger/dagger

<!-- BEGIN modules -->

| Module            | Path                           | What it is                                                                                                                                                                                                                           |
| :---------------- | :----------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `dagger-generate` | [`cmd/generate`](cmd/generate) | A Dagger module that writes what a workspace records of its Dagger modules: Config records the modules, and the clients each imports, in dagger.toml, and Engine pins every Dagger CLI and engine the workspace names to one release |
| `dagger-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's Dagger modules: their names, no empty directories, and that no two generators claim the same part of a file                                                                              |

<!-- END modules -->

`dagger-generate` writes what a workspace records of its Dagger modules:
`dagger-generate/config` records the modules, and the clients each imports, in
`dagger.toml`, and `dagger-generate/engine` pins every Dagger CLI and engine the
workspace names to one release. This repository's tool modules are written by
[`generate`](../../../.dagger/modules/generate), one of its own modules, since
they follow this repository's own record and templates.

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

## Library

<!-- BEGIN library -->

| Package                                                                        | What it does                                                                                                                                                                                                                                                                                                                                                                       | Plain Go |
| :----------------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/argument`](pkg/argument)                                                 | Says where a tool module mounts a Dagger File, Directory or Secret it passes to its CLI, and how it passes the path: so a caller hands the CLI the value itself, identified by its content, rather than a path it must first arrange to exist in the CLI's container                                                                                                               | yes      |
| [`pkg/certificate`](pkg/certificate)                                           | Makes the TLS certificates a run serves with, as Dagger values: each signs itself, so a client trusts the one certificate it is handed and nothing else, and none outlives the run it was made for                                                                                                                                                                                 | no       |
| [`pkg/cli`](pkg/cli)                                                           | Reads and writes the record a tool module is written from, its tool.yaml, and says which command-line framework a CLI reads its commands with                                                                                                                                                                                                                                      | yes      |
| [`pkg/collection`](pkg/collection)                                             | Finds the items of a collection a declaration.Files declares a check for each item of, such as the Go modules of the workspace or their tests, and resolves the sources of the root and of each item                                                                                                                                                                               | no       |
| [`pkg/dagger/compatibility`](pkg/dagger/compatibility)                         | Compares the interfaces of a workspace's Dagger modules, as Dagger's type definitions give them, and reports each change a caller of the older interface could break on: a removed or renamed module, object, function, field, argument or enum value; a changed argument, field or return type; an optional argument made required, or a new required argument; a changed default | yes      |
| [`pkg/dagger/manifest`](pkg/dagger/manifest)                                   | Reads what a Dagger module's manifest, dagger-module.toml, says of the module: the name it gives its directory                                                                                                                                                                                                                                                                     | yes      |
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

<details><summary>pkg/cli</summary>

Package cli reads and writes the record a tool module is written from, its
tool.yaml, and says which command-line framework a CLI reads its commands with.
The tool generators write a module from its record, which keeps what they
resolved, so that whether it still holds at the version env.yaml pins can be
checked again.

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

<details><summary>pkg/dagger/manifest</summary>

Package manifest reads what a Dagger module's manifest, dagger-module.toml, says
of the module: the name it gives its directory.

Dagger owns the manifest's keys, so each read is lenient and takes only the keys
it needs.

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
it by its name. A stand-in may be open, so that several packages contribute what
it finds, and a Discovery may exclude what other stand-ins find.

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

<!-- END library -->

## No empty directories

`dagger-validate/empty-directories` fails when the workspace has an empty
directory. Dagger's cache keys a directory by its whole tree, empty directories
included, but git stores none. A checkout holding one is therefore a different
input from every clone of the same commit, and a clone re-runs every check that
reads the workspace, though every file matches.

## Running it

<!-- BEGIN running -->

| Command                                                                               | What it does                                                                  |
| :------------------------------------------------------------------------------------ | :---------------------------------------------------------------------------- |
| [`dagger call dagger-generate --help`](cmd/generate)                                  | lists the functions of `dagger-generate`                                      |
| [`dagger call dagger-validate --help`](cmd/validate)                                  | lists the functions of `dagger-validate`                                      |
| [`dagger check dagger-validate/empty-directories`](cmd/validate/main.go#L38)          | fails when the workspace has an empty directory                               |
| [`dagger check dagger-validate/skips`](cmd/validate/skips.go#L34)                     | fails when a skip in dagger.toml names no function of its module              |
| [`dagger generate --generator=dagger-generate/config -y`](cmd/generate/config.go#L80) | records the workspace's modules, and the clients each imports, in dagger.toml |
| [`dagger generate --generator=dagger-generate/engine -y`](cmd/generate/engine.go#L92) | pins every Dagger CLI and engine the workspace names to one release           |

<!-- END running -->
