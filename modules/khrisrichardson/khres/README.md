<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# khrisrichardson/khres

<!-- BEGIN modules -->

| Module      | Path                             | What it is                                                                                                                                                                                    |
| :---------- | :------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `pins`      | [`cmd/pins`](cmd/pins)           | A Dagger module that looks up what is newer than a workspace's marked pins and moves them to it, and raises them past their known vulnerabilities                                             |
| `reconcile` | [`cmd/reconcile`](cmd/reconcile) | A Dagger module that brings every generated file of a Dagger workspace up to date, running each generator a change affects until none changes anything, and plans the checks a change affects |

<!-- END modules -->

The concepts this repository owns, rather than a tool it wraps. Each package is
named for what it does, in established words, and depends only on the packages
below it: `reference` on nothing here, `forge` on `reference`, and `checks` on
`forge`, `reference` and the engine.

[`engine`](engine) plans which checks and generators a change affects and runs
the generators, [`outcome`](outcome) holds how a check ended,
[`formatter`](formatter) finds the files a formatter formats, and
[`suppression`](suppression) expires a comment that silences a linter for now.
Each is a Go module of its own, so importing one brings in nothing the other
packages need.

[`cmd/pins`](cmd/pins) moves the pinned versions of any workspace. Its
[README](cmd/pins/README.md) says how.

<!-- BEGIN library -->

| Package                                                                              | What it does                                                                                                                                                                                                                                                                                                                                                                   | Plain Go |
| :----------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`checks`](checks)                                                                   | Defines a check, and a generator, as a value, with no Dagger in it, so that the Dagger function that is the check and what runs it anywhere else judge by the same code                                                                                                                                                                                                        | yes      |
| [`checks/host`](checks/host)                                                         | Runs checks and generators on a Git checkout on the host, with no Dagger: the fast way to hear what a check would say, before Dagger, whose verdict counts, says it, and to see or make what a generator would change                                                                                                                                                          | yes      |
| [`engine/collection`](engine/collection)                                             | Finds the items of a collection a declaration.Files declares a check for each item of, such as the Go modules of the workspace or their tests, and resolves the sources of the root and of each item                                                                                                                                                                           | no       |
| [`engine/dagger/toml`](engine/dagger/toml)                                           | Reads what a workspace's dagger.toml records                                                                                                                                                                                                                                                                                                                                   | yes      |
| [`engine/declaration`](engine/declaration)                                           | Declares what a check or generator of this workspace's Dagger modules reads and writes: its Files, the outputs it writes whole or shares, and the parts of a shared file it owns                                                                                                                                                                                               | no       |
| [`engine/declaration/declarationtest`](engine/declaration/declarationtest)           | Holds a kind of part of a file to the rules ownership rests on                                                                                                                                                                                                                                                                                                                 | yes      |
| [`engine/declaration/model`](engine/declaration/model)                               | Declares, with no Dagger in it, what a check or generator of this workspace's Dagger modules reads and writes: its Files, the outputs it writes whole or shares, and the parts of a shared file it owns                                                                                                                                                                        | yes      |
| [`engine/declaration/semantic`](engine/declaration/semantic)                         | Registers VersionField, the kind of part that owns a field of a YAML or JSON file whose value is a semantic version, so that a floor may raise it                                                                                                                                                                                                                              | no       |
| [`engine/discovery`](engine/discovery)                                               | Finds what each stand-in a Files reads stands for                                                                                                                                                                                                                                                                                                                              | yes      |
| [`engine/discovery/directory`](engine/discovery/directory)                           | Adapts the discovery package to Dagger, so the engine's model of discovery reads Dagger's trees without importing Dagger itself: Resolved reads the workspace through a Files with what each Discovery it reads finds in place of its stand-in, each Discovery reading Dagger's Directory through tree/directory                                                               | no       |
| [`engine/discovery/discoverytest`](engine/discovery/discoverytest)                   | Holds a Discovery, a collection among them, to the rules a plan rests on                                                                                                                                                                                                                                                                                                       | yes      |
| [`engine/git/attributes`](engine/git/attributes)                                     | Reads which files a workspace's .gitattributes files mark generated: the ones a generator writes, whose stale check, not a formatter or linter, decides whether they are right                                                                                                                                                                                                 | yes      |
| [`engine/git/attributes/directory`](engine/git/attributes/directory)                 | Reads which files of a Dagger Directory its .gitattributes files mark generated, as the attributes package reads a tree.Tree, so a Dagger function can filter them out of the Directory it passes on                                                                                                                                                                           | no       |
| [`engine/git/ignore`](engine/git/ignore)                                             | Reads which files .gitignore files ignore, as Git does                                                                                                                                                                                                                                                                                                                         | yes      |
| [`engine/git/pattern`](engine/git/pattern)                                           | Matches paths as Git's .gitattributes and .gitignore files name them                                                                                                                                                                                                                                                                                                           | yes      |
| [`engine/git/planted`](engine/git/planted)                                           | Writes a small Git repository, for a check that reads commits to be run on ones made for it                                                                                                                                                                                                                                                                                    | yes      |
| [`engine/git/planted/directory`](engine/git/planted/directory)                       | Gives the repository the planted package writes as a Dagger Directory, so a check that reads a workspace's commits can be run on it                                                                                                                                                                                                                                            | no       |
| [`engine/ownership`](engine/ownership)                                               | Holds the generators of a workspace to what each declares it writes: what a generator changes beyond its declared outputs, and which files, or parts of files, two generators both own: a conflict                                                                                                                                                                             | yes      |
| [`engine/ownership/declarations`](engine/ownership/declarations)                     | Finds what each generator of the workspace declares it reads and writes: the Files each module's source declares, and, for the generator of an SDK, which is Dagger's and so has no source to declare it, what RegisterBuiltin registers for the SDK                                                                                                                           | yes      |
| [`engine/ownership/declarations/directory`](engine/ownership/declarations/directory) | Adapts the declarations package to Dagger, so the engine's reading of what each generator and check declares reads Dagger's trees without importing Dagger itself: each function lists what Dagger finds in the workspace's artifacts, reads a Dagger Directory through tree/directory, and asks the declarations package                                                      | no       |
| [`engine/ownership/hold`](engine/ownership/hold)                                     | Holds a generator to what it declares it writes, as it runs: a generator defers Changes first, so it refuses a change outside its declarations however it runs, under a reconcile or a plain dagger generate                                                                                                                                                                   | no       |
| [`engine/reconcile`](engine/reconcile)                                               | Brings what generators write up to date with a change to the workspace, as COSI's controllers reconcile resources: a change affects each generator that reads what it changed, or whose code it changed, its own or that of a module it uses as a client, or that a setting gives what it changed; the changes those make affect the next, until no generator changes anything | yes      |
| [`engine/reconcile/workspace`](engine/reconcile/workspace)                           | Runs a reconcile on a Dagger workspace: it implements the planner's State over the workspace, its generators and their changesets, and plans the checks a change affects, what it affects of a reconcile, and what the changes of the Git history affected                                                                                                                     | no       |
| [`engine/region`](engine/region)                                                     | Finds the named regions of a Markdown file, which a generator claims with the declaration package's Regions, and writes other text in them: each lies between the HTML comments \<!-- BEGIN name --> and \<!-- END name -->                                                                                                                                                    | yes      |
| [`engine/tree`](engine/tree)                                                         | Defines what the engine's model reads of a file tree and of a change to one, with no Dagger in it: the model is plain Go over these ports, and tree/directory adapts Dagger's Directory and Changeset to them                                                                                                                                                                  | yes      |
| [`engine/tree/checkout`](engine/tree/checkout)                                       | Reads a Git checkout on the host as trees, a commit's and the working tree's as it stands, and applies a change to the working tree                                                                                                                                                                                                                                            | yes      |
| [`engine/tree/directory`](engine/tree/directory)                                     | Adapts Dagger's Directory and Changeset to the tree package's ports, so the engine's model reads Dagger's trees without importing Dagger itself                                                                                                                                                                                                                                | no       |
| [`engine/tree/treetest`](engine/tree/treetest)                                       | Holds every implementation of the tree package's ports to the same results, so a tree held in memory can stand in for Dagger's in a test only as far as the two agree                                                                                                                                                                                                          | yes      |
| [`formatter`](formatter)                                                             | Finds the files a formatter's generator formats, and fails when there are none, so that its stale check never passes on files nothing read                                                                                                                                                                                                                                     | no       |
| [`outcome`](outcome)                                                                 | Judges how a check ended from its receipt, a SARIF 2.1.0 run, and carries the receipt to whoever reads the check's result                                                                                                                                                                                                                                                      | yes      |
| [`outcome/control`](outcome/control)                                                 | Runs a check on planted inputs and judges whether it ended on each as it must                                                                                                                                                                                                                                                                                                  | yes      |
| [`pkg/advisories`](pkg/advisories)                                                   | Registers the sources of a workspace's known vulnerabilities, one for each ecosystem whose packages the workspace pins, and writes and applies the file that records them                                                                                                                                                                                                      | no       |
| [`pkg/advisories/marked`](pkg/advisories/marked)                                     | Finds the pins that a marker names as one ecosystem's packages, and raises each out of its known vulnerabilities, within the rules of a workspace                                                                                                                                                                                                                              | no       |
| [`pkg/builds`](pkg/builds)                                                           | Registers with the engine's discovery the tool modules that build their CLI from source, and those that show whether a host installs one as its module does, each a collection whose every item a check runs for on its own                                                                                                                                                    | yes      |
| [`pkg/checks/stability`](pkg/checks/stability)                                       | Measures how stable each package of a repository is, and reports a package that depends on a less stable one, after Robert Martin's Stable Dependencies and Stable Abstractions principles                                                                                                                                                                                     | yes      |
| [`pkg/cli`](pkg/cli)                                                                 | Reads and writes the record a tool module is written from, its tool.yaml, and says which command-line framework a CLI reads its commands with                                                                                                                                                                                                                                  | yes      |
| [`pkg/command`](pkg/command)                                                         | Defines how a tool is run, as plain data: what runs it writes a Request and reads a Result, and an adapter, a Runner, does the running, so a check's or a generator's body names no place it runs in                                                                                                                                                                           | yes      |
| [`pkg/command/commandtest`](pkg/command/commandtest)                                 | Holds every implementation of command.Runner to the same results: Cases are runs of a POSIX shell, which each implementation's test makes and judges, with the variable Caller set in its own environment                                                                                                                                                                      | yes      |
| [`pkg/command/container`](pkg/command/container)                                     | Runs a tool in its Dagger module's container: it implements command.Runner over the request's tree, mounted in the container                                                                                                                                                                                                                                                   | no       |
| [`pkg/command/host`](pkg/command/host)                                               | Runs a tool as a process on the host, with no container: it implements command.Runner over a copy of the request's tree, in a directory of its own that it removes after                                                                                                                                                                                                       | yes      |
| [`pkg/forge`](pkg/forge)                                                             | Orders issues by the blockers each one declares, on any forge                                                                                                                                                                                                                                                                                                                  | yes      |
| [`pkg/pins`](pkg/pins)                                                               | Reads a workspace's pins: the values of YAML files that a `# kpt-set` setter writes, as kpt's setters package reads one, in the files kpt's .krmignore does not leave out, and finds the KRM functions, among which are those that resolve them                                                                                                                                | no       |
| [`pkg/pins/apply`](pkg/pins/apply)                                                   | Moves a workspace's marked pins to the versions a lookup found, as Renovate's report.json says them                                                                                                                                                                                                                                                                            | no       |
| [`pkg/pins/hosts`](pkg/pins/hosts)                                                   | Names the public hosts that packages and advisories come from, in the one place that names them                                                                                                                                                                                                                                                                                | yes      |
| [`pkg/pins/inventory`](pkg/pins/inventory)                                           | Writes the pins of a workspace as a CycloneDX 1.6 bill of materials, from the values the marker package reads and the sources dagger.toml names                                                                                                                                                                                                                                | yes      |
| [`pkg/pins/marker`](pkg/pins/marker)                                                 | Reads the pins of a file by their marker: a string value with a comment on its line that names the value's package by its Package URL (purl, ECMA-427), without a version                                                                                                                                                                                                      | yes      |
| [`pkg/pins/policy`](pkg/pins/policy)                                                 | Reads which releases a workspace lets each of its pins move to, and how long one waits                                                                                                                                                                                                                                                                                         | yes      |
| [`pkg/pins/policy/limits`](pkg/pins/policy/limits)                                   | Writes rules into a workspace's update policy that keep pins within a range that something other than a person sets                                                                                                                                                                                                                                                            | yes      |
| [`pkg/pins/registry`](pkg/pins/registry)                                             | Says what kind of registry the packages of each type of purl are of: which is the public one, and how Renovate looks a package up there or in another of the kind                                                                                                                                                                                                              | yes      |
| [`pkg/pins/renovate`](pkg/pins/renovate)                                             | Has Renovate look up a workspace's marked pins                                                                                                                                                                                                                                                                                                                                 | yes      |
| [`pkg/pins/report`](pkg/pins/report)                                                 | Writes what a lookup found of a workspace's marked pins as Renovate's report.json, the form pkg/pins/apply reads                                                                                                                                                                                                                                                               | yes      |
| [`pkg/pins/requirements`](pkg/pins/requirements)                                     | Reads what a workspace's Go modules require, each as a pin the update policy and the lookup know                                                                                                                                                                                                                                                                               | no       |
| [`pkg/reference`](pkg/reference)                                                     | Parses and writes cross-references: a citation in code, a comment or a document of a rule, a decision or other code, in one grammar a machine can read                                                                                                                                                                                                                         | yes      |
| [`pkg/sources`](pkg/sources)                                                         | Names where what a module runs with comes from, each source by its Package URL (purl, ECMA-427) and no version: a Wolfi, npm or crates.io package, a GitHub repository, an image, or a file a URL downloads                                                                                                                                                                    | yes      |
| [`suppression`](suppression)                                                         | Judges the reason a comment gives for silencing a linter, where that comment is meant to be removed later                                                                                                                                                                                                                                                                      | yes      |

<details><summary>go get modules/khrisrichardson/khres/checks</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/khrisrichardson/khres/checks@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/outcome@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT"
```

</details>

<details><summary>go get modules/khrisrichardson/khres/engine</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/khrisrichardson/khres/engine@$COMMIT"
```

</details>

<details><summary>go get modules/khrisrichardson/khres/formatter</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/khrisrichardson/khres/formatter@$COMMIT" \
	"$at/dagger/dagger/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/outcome@$COMMIT"
```

</details>

<details><summary>go get modules/khrisrichardson/khres/outcome</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/khrisrichardson/khres/outcome@$COMMIT"
```

</details>

<details><summary>go get modules/khrisrichardson/khres/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/google/osv.dev/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>go get modules/khrisrichardson/khres/suppression</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/khrisrichardson/khres/suppression@$COMMIT"
```

</details>

<details><summary>checks</summary>

Package checks defines a check, and a generator, as a value, with no Dagger in
it, so that the Dagger function that is the check and what runs it anywhere else
judge by the same code. checks/host runs one on a checkout, without Dagger.

It rests on outcome, command, and the engine's tree and declaration model.

</details>

<details><summary>checks/host</summary>

Package host runs checks and generators on a Git checkout on the host, with no
Dagger: the fast way to hear what a check would say, before Dagger, whose
verdict counts, says it, and to see or make what a generator would change.

It rests on checks, and the engine's checkout and discovery.

</details>

<details><summary>engine/collection</summary>

Package collection finds the items of a collection a declaration.Files declares
a check for each item of, such as the Go modules of the workspace or their
tests, and resolves the sources of the root and of each item. Each collection is
a discovery.Discovery with Items, which the package that owns it registers; this
package looks it up by its name.

It rests on declaration, discovery, discovery/directory, tree and
tree/directory.

</details>

<details><summary>engine/declaration</summary>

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

<details><summary>engine/declaration/declarationtest</summary>

Package declarationtest holds a kind of part of a file to the rules ownership
rests on. declaration.RegisterPart checks only the form of its constructor. One
that says it owns more than it writes takes a value from the generator or the
person who writes it, and one that says less lets another write over it, and
nothing says so.

It is for the author of a kind, on a planted file, as testing/fstest.TestFS is
for the author of a file system.

</details>

<details><summary>engine/declaration/model</summary>

Package model declares, with no Dagger in it, what a check or generator of this
workspace's Dagger modules reads and writes: its Files, the outputs it writes
whole or shares, and the parts of a shared file it owns. It holds the registry
of those kinds of part, in which the package that owns a format registers its
own, with RegisterPart.

It imports no Dagger SDK and no other package of this workspace, so what reads a
declaration, such as the model of ownership and the planner, runs and is tested
without Dagger.

</details>

<details><summary>engine/declaration/semantic</summary>

Package semantic registers VersionField, the kind of part that owns a field of a
YAML or JSON file whose value is a semantic version, so that a floor may raise
it. It is apart from the declaration package, which every Dagger module that
declares its files is built from, since only a module that calls it needs what
compares versions.

</details>

<details><summary>engine/discovery</summary>

Package discovery finds what each stand-in a Files reads stands for. Each
stand-in is registered by the package that owns its concept, and the engine
registers none. Resolve finds what a Files reads in place of each stand-in it
reads. A collection, whose items are each a check of their own, is a Discovery
too, registered the same way by the package that owns it, and Collection returns
it by its name. A Discovery may exclude what other stand-ins find.

It is the engine's model of discovery, with no Dagger in it: each Discovery
reads a tree.Tree, and discovery/directory adapts it to Dagger's Workspace.

It rests on tree and the declaration model alone.

</details>

<details><summary>engine/discovery/directory</summary>

Package directory adapts the discovery package to Dagger, so the engine's model
of discovery reads Dagger's trees without importing Dagger itself: Resolved
reads the workspace through a Files with what each Discovery it reads finds in
place of its stand-in, each Discovery reading Dagger's Directory through
tree/directory.

It rests on declaration and its model, discovery, tree and tree/directory.

</details>

<details><summary>engine/discovery/discoverytest</summary>

Package discoverytest holds a Discovery, a collection among them, to the rules a
plan rests on. discovery.Register checks only the form of one. One that breaks a
rule gives a plan that leaves out a check, and nothing says so.

Test is for the author of one, on files planted to exercise every rule, as
testing/fstest.TestFS is for the author of a file system. Judge is for a
repository that uses one, on its own files, and says which rules those exercise.

</details>

<details><summary>engine/git/attributes</summary>

Package attributes reads which files a workspace's .gitattributes files mark
generated: the ones a generator writes, whose stale check, not a formatter or
linter, decides whether they are right. The same marks tell GitHub and GitLab to
collapse them in reviews, so there is one list.

A file is generated when linguist-generated, which GitHub reads, or
gitlab-generated, which GitLab reads, is set or true for it, and neither is
unset or false. What each is follows Git's rules, as git check-attr answers: for
each attribute, the last entry that matches in the deepest file decides, and the
root file may define macros. It reads only the files of the workspace, not a
clone's info/attributes nor a machine's own.

It rests on tree, git/pattern and the declaration model; its directory package
reads a Dagger Directory the same way.

</details>

<details><summary>engine/git/attributes/directory</summary>

Package directory reads which files of a Dagger Directory its .gitattributes
files mark generated, as the attributes package reads a tree.Tree, so a Dagger
function can filter them out of the Directory it passes on.

It rests on attributes, tree and tree/directory.

</details>

<details><summary>engine/git/ignore</summary>

Package ignore reads which files .gitignore files ignore, as Git does.

It rests on git/pattern.

</details>

<details><summary>engine/git/pattern</summary>

Package pattern matches paths as Git's .gitattributes and .gitignore files name
them.

Git's own rules are its wildmatch.c, which no Go package at hand follows for
every pattern: go-git's and git-lfs's miss some paths under \*\*, and doublestar
lets a/\*\* match a. The tests of git/attributes and git/ignore hold this to Git
itself.

</details>

<details><summary>engine/git/planted</summary>

Package planted writes a small Git repository, for a check that reads commits to
be run on ones made for it.

Its commits are the same each time, hash and all, so a control can name one, and
Dagger keeps what a check made of it.

It rests on nothing else here.

</details>

<details><summary>engine/git/planted/directory</summary>

Package directory gives the repository the planted package writes as a Dagger
Directory, so a check that reads a workspace's commits can be run on it.

It rests on planted.

</details>

<details><summary>engine/ownership</summary>

Package ownership holds the generators of a workspace to what each declares it
writes: what a generator changes beyond its declared outputs, and which files,
or parts of files, two generators both own: a conflict.

It rests on declaration and tree, and imports no Dagger: tree/directory adapts
Dagger's Changeset for a caller that has one.

</details>

<details><summary>engine/ownership/declarations</summary>

Package declarations finds what each generator of the workspace declares it
reads and writes: the Files each module's source declares, and, for the
generator of an SDK, which is Dagger's and so has no source to declare it, what
RegisterBuiltin registers for the SDK. It finds too what each module is built
from, as the SDKs RegisterBuiltin registers say. It reads the workspace through
a tree.Tree, with no Dagger in it; its directory package reads a Dagger
Directory, and the functions Dagger lists, through it.

A module in any language can state what its functions read and write as data, in
a declarations.yaml beside its manifest, and a workspace can state it beside its
dagger.toml for a module that it can't edit, with each name as
\<module>/\<function>. A module at the root of its repository shares that file,
and may name its functions alone in it. The fields are those of the declaration
package's Files and Output, and declarations.schema.json has them all. Inputs
are patterns from the root of the workspace, and a function that reads no file
of it says so with an empty list: a file that leaves them out is refused, and so
is a pattern that can match no file. Every change runs a check that no file
names. An output with a part shares its files, and one without owns them whole:

```text
functions:
  lint:
    inputs: ["**/*.py"]
  docs:
    inputs: ["src/**/*.py"]
    outputs:
    - paths: [README.md]
      part: {kind: Regions, arguments: [api]}
```

Nothing holds such a function to the inputs stated for it, as a Go module's is
by reading through its Files: a check that reads a file they leave out is not
run for a change to it. A module in a language whose SDK no package registers is
taken to be built from every file of its directory.

It calls a Part constructor a declaration names by the registration the
declaration model holds, takes an SDK from its own registry, and finds each
stand-in an SDK's code names through the discovery package's, so it rests on no
package that owns a kind of part, a stand-in or an SDK's language: a process
that reads declarations imports each such package, which registers its own, the
declaration package that a module declares its files through among them.

</details>

<details><summary>engine/ownership/declarations/directory</summary>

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

<details><summary>engine/reconcile</summary>

Package reconcile brings what generators write up to date with a change to the
workspace, as COSI's controllers reconcile resources: a change affects each
generator that reads what it changed, or whose code it changed, its own or that
of a module it uses as a client, or that a setting gives what it changed; the
changes those make affect the next, until no generator changes anything.

The generators declare what they read and write, in their model.Files, so the
order they run in follows from the declarations rather than from a list: a
generator that writes a file another reads, or is built from, runs first, since
the other's output depends on it. Generators of which none writes for another
run at once, each against the workspace as it stands, and their changes apply in
turn; should two change the same file, the later runs again on the result, so a
reconcile settles where running them one at a time would.

Generators may be built from each other through their clients, as one that
writes a module's bindings is from the module that pins what they are of, and no
order puts each after the other. None is needed: a change to a client affects
what uses it, whatever ran first, so when nothing is left to run, each generator
last ran on what its clients are now. So a loop through a client is not refused,
as one of modules each built from what the other writes whole is. Its generators
run one at a time, since two that ran at once, each on what the other wrote
before, could change places for ever.

It imports no Dagger SDK: it runs generators through a State, which an adapter
implements over a workspace that runs them.

A generator that fails, as one may on a workspace another has yet to bring up to
date, runs again when a change affects it, as a controller is queued again; the
reconcile fails only for a generator whose last run failed. A change a
generator's declaration does not allow fails it at once.

Once none is left to run, each generator whose last run changed the workspace
runs again, on what that run wrote. One that changes it then reads its own
output, as one that adds a line to its file does, and the reconcile fails: the
generator's stale check would, on what this one left. So does one that only its
second run would settle. One that reads the network is left out, since its
sources may have changed between the two.

One that reads the network runs once a reconcile, so what it wrote may be behind
a change made after it ran. The log names each such generator: another reconcile
runs it on that change.

</details>

<details><summary>engine/region</summary>

Package region finds the named regions of a Markdown file, which a generator
claims with the declaration package's Regions, and writes other text in them:
each lies between the HTML comments \<!-- BEGIN name --> and \<!-- END name -->.
A generator fills a table where its reader is, and leaves the rest of the file
as written.

It rests on nothing but Go's library.

</details>

<details><summary>engine/tree</summary>

Package tree defines what the engine's model reads of a file tree and of a
change to one, with no Dagger in it: the model is plain Go over these ports, and
tree/directory adapts Dagger's Directory and Changeset to them.

FS and Diff implement the ports once, over io/fs: os.DirFS reads the host's
files, and Files holds a tree in memory, for tests and for any caller with the
files at hand. They match paths with moby/patternmatcher, which Dagger's own
matcher is forked from, matching each path as Dagger's Directory.glob does.
treetest holds every implementation to the same results.

Edits are what a generator does to a tree, for each implementation to make.

</details>

<details><summary>engine/tree/checkout</summary>

Package checkout reads a Git checkout on the host as trees, a commit's and the
working tree's as it stands, and applies a change to the working tree. So what
reads the engine's trees can run with no Dagger, on the change a branch makes,
and its own change can be written back.

Each is read whole, into memory, so it stays as it was while the files change.
It holds what Git keeps of a file: its contents, whether it may be run, and, for
a symbolic link, what it points to, which reading through the tree follows only
inside it. The working tree's contents are the files' own, so where Git converts
line endings or filters contents on checkout, every file it converts differs
from its commit's.

It reads Git's objects and index with go-git, and .gitignore files with
git/ignore, since go-git's own reading ignores files Git does not.

It rests on tree and git/ignore.

</details>

<details><summary>engine/tree/directory</summary>

Package directory adapts Dagger's Directory and Changeset to the tree package's
ports, so the engine's model reads Dagger's trees without importing Dagger
itself.

It rests on tree.

</details>

<details><summary>engine/tree/treetest</summary>

Package treetest holds every implementation of the tree package's ports to the
same results, so a tree held in memory can stand in for Dagger's in a test only
as far as the two agree. Run holds one that a Go test can make to them, with
Judge, which a check of Dagger's own trees calls. EditCases are the rules every
implementation of tree.Edits holds to.

It rests on tree.

</details>

<details><summary>formatter</summary>

Package formatter finds the files a formatter's generator formats, and fails
when there are none, so that its stale check never passes on files nothing read.

It rests on the engine's reading of .gitattributes, on the outcome package, and
on the identity of the Dagger module that calls it.

</details>

<details><summary>outcome</summary>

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
it found. Given and Reported list an input, and say whether the tool was only
handed it or named it in its own output, since a list of what a tool was handed
does not show that it read any of it.

A first-party check, one that runs no tool but its own module's code, names
itself as the driver, its module and function, and gives as its version the
digest of its module's source as Dagger loaded it, which changes whenever the
code that judges does. Its version is never waived, and never a build's
"(devel)", which names nothing. Dagger tells a module pinned by a Git commit
from a local load only by reading the whole checkout, so the digest serves both.

A check returns Err, whose error carries the receipt for both blocking outcomes,
as a SARIF 2.1.0 log of the one run, and calls Record, which leaves its small
form in the trace, and prints it as one line, for a clean one too.

A program reads the log from Dagger's API, as the value named Value of the error
of a check that did not pass, and tells the two blocking outcomes apart by its
invocation's executionSuccessful alone: true is findings, and false could not
run. A failed check whose error holds no such value could not run either, since
something stopped it before it judged.

Every check that keeps a receipt follows one rule:

- A guard's error path is never a pass. A check that cannot read what it judges,
  as when its tool fails to start or its output does not parse, ends could not
  run, never clean.

What decides a check, its permissions, allow lists and switches, is read from
the tree it judges, so a change can grant itself what the check would refuse. A
person has to review each change to them.

</details>

<details><summary>outcome/control</summary>

Package control runs a check on planted inputs and judges whether it ended on
each as it must.

A check that passes may have found nothing wrong, or may be unable to find
anything: its tool's format changed, its rule matches nothing, or its error path
passes. So each check that reports findings has three controls, a planted input
each: one it must report, one it must pass, and one it cannot judge, which must
end could not run and never clean. A module runs its own checks' controls in a
check of its own, so whoever uses the module can run them too.

It rests on the outcome package.

</details>

<details><summary>pkg/advisories</summary>

Package advisories registers the sources of a workspace's known vulnerabilities,
one for each ecosystem whose packages the workspace pins, and writes and applies
the file that records them.

A source names the packages the workspace pins in its ecosystem, from that
ecosystem's own files, reads their advisories from its database, and raises each
pin below a fix to the fix. The package that knows an ecosystem registers its
source in init, as a part's owner registers the part, so a consumer that writes
or applies the file names no ecosystem: it reads one section of the file for
each registered source, keyed by the source's name.

The file also records which packages each source was asked about, so that one
with no known vulnerability differs from one that nobody looked up. Unasked
names those. The file covers what a lock locks beside the pins, where a source
can read that, so that a check of it can judge by the file, as Recorded reads
it, or by what Ask asks now where there is no file. AskedOn returns the day the
file was written, since the revision a source records of its database is no
older for a file that was written long ago. Differences finds what a file says
otherwise than the sources do, as one that was edited does.

</details>

<details><summary>pkg/advisories/marked</summary>

Package marked finds the pins that a marker names as one ecosystem's packages,
and raises each out of its known vulnerabilities, within the rules of a
workspace.

It is what the sources of advisories for such packages have in common. The
ecosystem's package says how it names a package and how its database says what
fixes one, and registers the source.

</details>

<details><summary>pkg/builds</summary>

Package builds registers with the engine's discovery the tool modules that build
their CLI from source, and those that show whether a host installs one as its
module does, each a collection whose every item a check runs for on its own. It
is not part of cli, which reads one record and depends on no module.

</details>

<details><summary>pkg/checks/stability</summary>

Package stability measures how stable each package of a repository is, and
reports a package that depends on a less stable one, after Robert Martin's
Stable Dependencies and Stable Abstractions principles.

A package's instability is its efferent couplings (the repository's packages it
imports) over its total couplings (those plus the repository's packages that
import it): 0 is depended on and depends on nothing, 1 the reverse. Its
abstractness is the share of its named types that are interfaces. Its distance
from the main sequence, |abstractness + instability - 1|, is 0 for a package as
abstract as it is stable, and grows for one that is concrete and depended on, or
abstract and depended on by nothing.

Only the repository's own packages count: a dependency outside it is neither an
efferent coupling nor measured.

</details>

<details><summary>pkg/cli</summary>

Package cli reads and writes the record a tool module is written from, its
tool.yaml, and says which command-line framework a CLI reads its commands with.
The tool generators write a module from its record, which keeps what they
resolved, so that whether it still holds at the version pinned.go pins can be
checked again.

</details>

<details><summary>pkg/command</summary>

Package command defines how a tool is run, as plain data: what runs it writes a
Request and reads a Result, and an adapter, a Runner, does the running, so a
check's or a generator's body names no place it runs in.

A Result is a tool that ran and ended with a status its record gives a meaning.
A tool that never ran, was killed, passed its time limit or ended with any other
status is an error, so no caller takes it for a clean one.

commandtest holds every adapter to the same results.

It rests on cli and the engine's tree.

</details>

<details><summary>pkg/command/commandtest</summary>

Package commandtest holds every implementation of command.Runner to the same
results: Cases are runs of a POSIX shell, which each implementation's test makes
and judges, with the variable Caller set in its own environment.

Outliving and Leaving are runs with a child whose end no result shows, so each
implementation's test looks for itself that the child is gone.

It rests on command, cli and the engine's tree.

</details>

<details><summary>pkg/command/container</summary>

Package container runs a tool in its Dagger module's container: it implements
command.Runner over the request's tree, mounted in the container.

It rests on command and the engine's tree.

</details>

<details><summary>pkg/command/host</summary>

Package host runs a tool as a process on the host, with no container: it
implements command.Runner over a copy of the request's tree, in a directory of
its own that it removes after.

It is no sandbox. The tool runs as the user who runs it, so it can read and
write what they can outside the tree, and reach the network, which the result
says when the request forbids it. A process the tool starts is killed when the
tool ends or its time is up, unless it left the tool's process group.

Installer gives a Runner the binaries it runs.

It rests on command and the engine's tree.

</details>

<details><summary>pkg/forge</summary>

Package forge orders issues by the blockers each one declares, on any forge.

An issue declares its blockers in one line of its body, each as ParseID reads
it:

```text
blocked-by: #250, owner/name#12, https://github.com/dagger/dagger/issues/11072
```

One that names no repository is an issue of the same repository. The line
travels with the issue's text, so it reads the same on every forge, whatever
links the forge keeps or enforces. Order reports, across the issues it is given,
which are ready, which wait and on what, and every cycle.

</details>

<details><summary>pkg/pins</summary>

Package pins reads a workspace's pins: the values of YAML files that a \`#
kpt-set\` setter writes, as kpt's setters package reads one, in the files kpt's
.krmignore does not leave out, and finds the KRM functions, among which are
those that resolve them. It owns what the engine knows of them, and registers it
from its init: the parts of a file a generator may own of its pins, with
declaration.RegisterPart, and the stand-ins Files, for the files that hold pins,
and Transformers and FunctionSources, for what the KRM functions are built from,
with discovery.Register.

It rests on the engine's declaration, discovery and tree packages, on the marker
and sources packages, on Go's module package, for the files a KRM function's Go
packages embed, on kpt's setters and krmignore packages, and on kustomize's
krm/function package, which finds the KRM functions, and krm/document, which
finds the KRM documents. It reads a tree.Tree, with no Dagger in it.

</details>

<details><summary>pkg/pins/apply</summary>

Package apply moves a workspace's marked pins to the versions a lookup found, as
Renovate's report.json says them. It finds each pin by its marker, edits its
version and what fixes its content together, where they stand, and leaves every
other byte of the file.

A pin is written only once what it names was looked up here: the report says
which version is new, and never what a version is. Each pin is judged alone. One
that is refused, or that could not be judged, is not written, and the others
are. A pin the report has no entry for could not be judged either. A version the
report holds back, as one released too recently, moves no pin, and Result.Held
names it. Of several versions the report offers, a pin moves to the newest that
its update policy allows, and waits for each newer one. An image built too
recently moves none either, whatever the report says of it, since a lookup may
not know when a registry's images were published.

An entry of the report is about every pin of its package at its version, or,
when it has a depType, about those of the file that names.

It moves the pins of a Git tag and its commit, version@sha1:commit, which a tool
built from source has, and those of an image or of a file of a GitHub release,
version@sha256:digest. A file is read and hashed here, and the value that holds
its name at that version moves with it. So is an archive that a host outside
GitHub serves, when a package registers how that host is read.

It moves the commit of a GitHub Action or a Dagger module, which has no version
beside it, to one that a tag of a newer version names and that still has what
the pin uses at its path, and the commit pinned of a Git branch, which has the
branch's name in place of a tag, to a later one on that branch. A tag that names
another commit than it did is never taken for a branch.

It moves a version alone too: a package's, once its source has the version and
its publisher has not withdrawn it, and a Git tag's that the repository has.
Such a pin holds nothing that fixes its content, whatever its source publishes,
so that it moved says that the version is published and nothing of what is in
it.

Pins of one group move together or not at all. Those that are to be at one
version end at one. In any other group, a pin that has a newer version it can't
move to keeps the others where they are, and one that has none doesn't. A
version that the update policy leaves out is no newer one here, and a pin that
something else moves has none.

An update of any other kind of pin could not run, and says so. A pin whose
setter names a file of the workspace is refused: it is written from that file,
so it moves when the file does.

</details>

<details><summary>pkg/pins/hosts</summary>

Package hosts names the public hosts that packages and advisories come from, in
the one place that names them.

A workspace may name another host in place of each, in update-policy.yaml, or
keep what osv.dev says in advisories.json. So code that asks one of these reads
first what the workspace says, and code that names one by itself would pass over
that.

</details>

<details><summary>pkg/pins/inventory</summary>

Package inventory writes the pins of a workspace as a CycloneDX 1.6 bill of
materials, from the values the marker package reads and the sources dagger.toml
names.

A component is one package at one version, named by its canonical Package URL
(purl, ECMA-427) with what the value beside the marker says:

- an image's digest is its purl's version, and its tag the tag qualifier;
- a Git tag's commit is in the vcs\_url qualifier, since it names a commit and
  is not the hash of a file;
- the version of a GitHub Action or a Dagger module is its commit;
- a file's SHA-256 is the component's hash, and the \* of a file\_name is
  replaced by the release's tag, so the purl has the file's real name.

The places that pin it are its evidence's occurrences: the file, and the key or
constant in it. They have no line numbers, and the bill has no serial number and
no time, so the same pins give the same bytes.

</details>

<details><summary>pkg/pins/marker</summary>

Package marker reads the pins of a file by their marker: a string value with a
comment on its line that names the value's package by its Package URL (purl,
ECMA-427), without a version. In YAML the value is a scalar:

```text
PRETTIER: 3.10.3 # pin: pkg:npm/prettier
```

and in Go a string literal:

```text
const goVersion = "1.27.5" // pin: pkg:golang/go
```

and in TOML a string of one line, as the source of a module in dagger.toml:

```text
source = "github.com/o/r/dir@<commit>" # pin: pkg:github/o/r
```

and in a shell script what a variable or an element of an array is assigned,
also as the default of an expansion:

```text
VERSION=${VERSION:-1.2.3} # pin: pkg:npm/tool
```

and in HCL, as Terraform reads it, a string that an attribute is given:

```text
version = "1.2.3" # pin: pkg:npm/tool
```

A Dockerfile has no comment at the end of a line, so there the marker stands on
the line above, of an image that a FROM or a COPY names or of the value of an
ARG or an ENV:

```text
# pin: pkg:oci/tool?repository_url=ghcr.io/o/tool
FROM ghcr.io/o/tool:1.2.3@sha256:<digest>
```

So it does in a unit of systemd, a Quadlet of Podman's among them, above a
setting:

```text
# pin: pkg:oci/tool?repository_url=ghcr.io/o/tool
Image=ghcr.io/o/tool:1.2.3@sha256:<digest>
```

A commit is that of a release, whose tag names it. One of a branch has the
branch where a purl has a version, since the value has no place for it:

```text
source = "github.com/o/r/dir@<commit>" # pin: pkg:github/o/r@main
```

The value is the version alone, or the version with what fixes its content:
version@sha256:digest for a file or an image, version@sha1:commit for a Git tag.
Where another tool reads the value, it may start with a name, which must be the
one the purl has: repository:tag@sha256:digest for an image, and
owner/repository/path@commit for a GitHub Action, or
github.com/owner/repository/path@commit for a Dagger module, whose version is
its commit, and package=version for an APK, as apko lists one. A marker that
cannot be read, or that stands beside no value or several, is an error, never
skipped, since a pin nobody reads goes stale unseen. A comment of any but YAML
alone on its line that says something before the marker, as the examples above
do, is text. Write moves a pin where it stands.

</details>

<details><summary>pkg/pins/policy</summary>

Package policy reads which releases a workspace lets each of its pins move to,
and how long one waits.

The rules have Renovate's names and meanings, those of the options in
packageRules that a pin lookup here follows, so a kind of pin Renovate takes
over keeps its rules.

It is a strict subset. A rule names its pins by name or by a pattern with \* and
\*\*, and states a range, whether pre-releases count, an age in whole days,
whether a release needs a date to have that age, whether its pins wait for
someone's approval or are left to something else, and the group they move with.
It may state the day it holds until. Beside the rules, the policy may state the
age of every release that no rule states one for. Read refuses any other option,
a name or range that is a regular expression, a name that starts with ! to leave
pins out, an age in another unit, any condition but a day, and a rule without a
description, since what is passed over would look as if it held.

A Policy has every rule, one whose day has passed too, so what is written from
it does not change by itself. What looks for a newer version asks On for the
rules of its day.

It also names the workspace's private Go modules, in Renovate's env option,
since what looks a pin up must not ask a public host about one, and there too
the module proxies and the checksum database that Go asks in place of the public
ones. A rule names the registry that npm's packages, crates or Wolfi's packages
are read from in place of the public one, by its registryUrls. And the policy
names the mirrors of a public registry that a pin or a lock may name, in its
registryAliases, since a public host may be asked about what is there.

</details>

<details><summary>pkg/pins/policy/limits</summary>

Package limits writes rules into a workspace's update policy that keep pins
within a range that something other than a person sets.

The rules stand in a region of the policy, after the ones people write, since a
later rule's range replaces an earlier one's. So each states what the earlier
ones allow too, and only ever narrows it.

No two regions of one policy may limit the same pin: each would state the range
the other has written, and so hold it to that range after the other's own has
moved.

</details>

<details><summary>pkg/pins/registry</summary>

Package registry says what kind of registry the packages of each type of purl
are of: which is the public one, and how Renovate looks a package up there or in
another of the kind.

npm's, crates.io, PyPI, Wolfi's and servers of Helm charts are registered here.
A package that pins what another registry has, such as RubyGems', registers it
with Register in its init, so a program that imports it reads and moves those
pins as it does these. Images, Go modules and what a Git server holds have no
one registry, and are looked up in a way of their own.

</details>

<details><summary>pkg/pins/renovate</summary>

Package renovate has Renovate look up a workspace's marked pins. Ask writes what
Renovate is asked, a run for each registry, and Found reads its answers.

Renovate stops at the first registry that refuses it, whatever that one or
another answered before, and says nothing of any package it was asked about. In
a run of its own, a registry that refuses costs its own pins and no others.
GitHub, and a host asked for a file that names the newest version, cost only the
pins they refuse to answer for.

What a pin may move to is the update policy's to say, not Renovate's: each pin
has a rule here, of what the policy says of it. A pin the policy narrows is
asked about twice, once within what it allows and once without, so a version
that is held is named and never passed over in silence.

</details>

<details><summary>pkg/pins/report</summary>

Package report writes what a lookup found of a workspace's marked pins as
Renovate's report.json, the form pkg/pins/apply reads. Each package at one
version is an entry, named by its purl as pins.json names it, that says whether
the pin is current, moves, is held or could not be looked up. Where the lookup
found different things of its pins, each file that holds one has an entry of its
own, with the file as its depType.

It uses the fields Renovate has and adds none. Renovate marks a version it holds
as too young with pendingChecks. This package marks every held version so,
whatever holds it, and says what does in the entry's prBodyNotes.

</details>

<details><summary>pkg/reference</summary>

Package reference parses and writes cross-references: a citation in code, a
comment or a document of a rule, a decision or other code, in one grammar a
machine can read. An issue is cited as its tracker writes it, such as #250,
which its forge links and package forge reads.

```text
reference = kind ":" [ repository ] [ "//" path ] [ "#" anchor ] [ "@" stamp ]
kind      = "code" | "decision" | "rule"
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
text around it does, so neither is an anchor:

```text
code:github.com/owner/name//pkg/tree#Files.Glob
decision://releases-are-cut-weekly-from-the-commits#decision
rule://.golangci.yml#lll
```

A stamp makes a reference live or evidence. A live reference ("this implements
X") carries the digest of the node it cites, and a change to that node makes it
stale. An evidence reference ("measured at Y") carries the time and commit it
was made at, in the form of a Go pseudo-version's suffix, and is frozen. A
reference with no stamp names its target alone; tooling writes the stamp, never
a person.

</details>

<details><summary>pkg/sources</summary>

Package sources names where what a module runs with comes from, each source by
its Package URL (purl, ECMA-427) and no version: a Wolfi, npm or crates.io
package, a GitHub repository, an image, or a file a URL downloads. Each kind has
one function, so every reader names a source the same way.

</details>

<details><summary>suppression</summary>

Package suppression judges the reason a comment gives for silencing a linter,
where that comment is meant to be removed later.

Such a reason says any of pending:, owner: and exp:, and must then say all
three: what it waits for, who removes it, and the last day it may stay, as in
pending: #123 owner:name exp:2027-03-01. It knows no linter: its caller finds
the comments, and gives it the reason of each.

</details>

<!-- END library -->

```bash
cd modules/khrisrichardson/khres/pkg && go test ./...
```

## Running it

<!-- BEGIN running -->

| Command                                                                                 | What it does                                                                         |
| :-------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------- |
| [`dagger call pins --help`](cmd/pins)                                                   | lists the functions of `pins`                                                        |
| [`dagger call reconcile --help`](cmd/reconcile)                                         | lists the functions of `reconcile`                                                   |
| [`dagger check pins/advisories-age`](cmd/pins/advisoriesage.go#L54)                     | fails when advisories.json was written more than 14 days ago                         |
| [`dagger check pins/advisories-edited`](cmd/pins/advisoriesedited.go#L75)               | fails when advisories.json says what no source of advisories did                     |
| [`dagger check pins/held-fixes`](cmd/pins/heldfixes.go#L87)                             | fails when update-policy.yaml keeps a pin from the fix of a known vulnerability      |
| [`dagger check pins/markers`](cmd/pins/markers.go#L41)                                  | fails when a pin's marker cannot be read                                             |
| [`dagger check pins/planted`](cmd/pins/planted.go#L58)                                  | fails when a check of this module misses a planted problem                           |
| [`dagger check pins/update-policy`](cmd/pins/updatepolicy.go#L65)                       | fails when update-policy.yaml has a rule that no pin or requirement matches          |
| [`dagger check reconcile/conflicts`](cmd/reconcile/conflicts.go#L35)                    | fails when two generators own the same of a file                                     |
| [`dagger check reconcile/marks`](cmd/reconcile/marks.go#L43)                            | fails when a file is marked generated and no generator writes it                     |
| [`dagger check reconcile/paths`](cmd/reconcile/paths.go#L46)                            | fails when what a generator or a check declares is not there, or not all it is given |
| [`dagger check reconcile/planted`](cmd/reconcile/planted.go#L61)                        | fails when a check of what modules declare misses a planted problem                  |
| [`dagger check reconcile/skips`](cmd/reconcile/skips.go#L41)                            | fails when dagger.toml skips a function that would run, or runs a check it shouldn't |
| [`dagger generate --generator=pins/advisories -y`](cmd/pins/advisories.go#L61)          | writes advisories.json, the workspace's known vulnerabilities                        |
| [`dagger generate --generator=pins/floors -y`](cmd/pins/floors.go#L43)                  | raises every pin past its known vulnerabilities                                      |
| [`dagger generate --generator=pins/server-versions -y`](cmd/pins/serverversions.go#L50) | keeps each client library at or behind the server that the workspace pins            |

<!-- END running -->
