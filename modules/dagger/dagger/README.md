<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# dagger/dagger

<!-- BEGIN modules -->

| Module            | Path                           | What it is                                                                                                                                                                                                                                        |
| :---------------- | :----------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `dagger-generate` | [`cmd/generate`](cmd/generate) | A Dagger module that writes what a workspace records of its Dagger modules: Config records the modules, and the clients each imports, in dagger.toml, Lock moves what dagger.lock records, and Docs lists their checks and generators in Markdown |
| `dagger-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's Dagger modules: their names, no empty directories, and that no two generators claim the same part of a file                                                                                           |

<!-- END modules -->

`dagger-generate` writes what a workspace records of its Dagger modules:
`dagger-generate/config` records the modules, and the clients each imports, in
`dagger.toml`, `dagger-generate/lock` moves what `dagger.lock` records, and
`dagger-generate/docs` lists their checks and generators in the workspace's
Markdown. This repository's tool modules, and the pins of its Dagger CLI and
engine, are written by [`generate`](../../../.dagger/modules/generate), one of
its own modules, since they follow this repository's own record, templates and
pins.

## dagger.toml

`dagger-generate/config` writes `dagger.toml`'s modules and clients, so nobody
does by hand. A module is a directory with a `dagger-module.toml`, which names
it. Its clients are the modules its Go, but what the SDK generates, imports from
`internal/dagger/clients/`. Config writes a scope `dagger.toml` lacks, with the
clients its module imports, as text, since a new module's code imports clients
before any is recorded; removes one whose directory is gone; and adds and
removes a recorded module's clients through Dagger's `Workspace` API
(`withClient`, `withoutClient`, `withoutModule`), the calls the `dagger` CLI
makes, with no CLI in between. It writes every scope in one order, formatted as
dprint formats it. It writes `dagger.toml` and removes client directories, and
nothing else: the generated code is `go-sdk/generate`'s. The SDK and the module
settings stay as written. Its stale check fails when `dagger.toml` drifts from
the code.

Config also removes every client directory no recorded client generates, so a
client dropped from `dagger.toml` by hand is caught by the same stale check.

A new client follows from its import, too: write the import,
`dagger/<module>/internal/dagger/clients/<client>`, and
`reconcile dagger-workspace` records the client in `dagger.toml`, then
`go-sdk/generate` writes its package. Config reads only a file's imports, so it
needs no package to exist yet.

## dagger.lock

`dagger.lock` holds what Dagger resolves for itself, such as the commit a
module's version names. `dagger-generate/lock` moves each to what its source
resolves to now. That changes over time with no change to the workspace, so
leave its stale check out, and run it when an upgrade is wanted:

```toml
[modules.dagger-generate]
check.skip = ["lock/stale"]
```

## Tables of checks and generators

`dagger-generate/docs` keeps a table of the workspace's checks wherever a
Markdown file holds the comments `<!-- BEGIN checks -->` and
`<!-- END checks -->`, each on a line of its own, and one of its generators
between the same two with `generators` for `checks`.

It writes only between them, and adds none, so a file without them stays as
written. A file at the workspace's root lists every module's functions, and any
other file those of the modules in its directory and below. Each row is the
summary Dagger shows for the function, with a link to where a Go module declares
it. A function that `dagger.toml` skips is listed too, since the table describes
the module, not what one workspace runs.

The tables are laid out as Prettier lays them out, so a workspace that formats
its Markdown with Prettier needs nothing more. The exception is Prettier's
`proseWrap: never`, which packs a wide table's columns: there, leave the file
that holds the table out of Prettier.

## Library

<!-- BEGIN library -->

| Package                                                | What it does                                                                                                                                                                                                                                                                                                                                                                       | Plain Go |
| :----------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/argument`](pkg/argument)                         | Says where a tool module mounts a Dagger File, Directory or Secret it passes to its CLI, and how it passes the path: so a caller hands the CLI the value itself, identified by its content, rather than a path it must first arrange to exist in the CLI's container                                                                                                               | yes      |
| [`pkg/certificate`](pkg/certificate)                   | Makes the TLS certificates a run serves with, as Dagger values: each signs itself, so a client trusts the one certificate it is handed and nothing else, and none outlives the run it was made for                                                                                                                                                                                 | no       |
| [`pkg/dagger/compatibility`](pkg/dagger/compatibility) | Compares the interfaces of a workspace's Dagger modules, as Dagger's type definitions give them, and reports each change a caller of the older interface could break on: a removed or renamed module, object, function, field, argument or enum value; a changed argument, field or return type; an optional argument made required, or a new required argument; a changed default | yes      |
| [`pkg/dagger/flag`](pkg/dagger/flag)                   | Names the flag dagger call makes of a function's argument, and says which of those names Dagger's CLI has already taken for its own flags                                                                                                                                                                                                                                          | yes      |
| [`pkg/dagger/function`](pkg/dagger/function)           | Lists the functions of a workspace's Dagger modules that are marked as checks or as generators, and says where each is declared, for a document that describes them                                                                                                                                                                                                                | no       |
| [`pkg/dagger/interfaces`](pkg/dagger/interfaces)       | Reads the interfaces of a workspace's Dagger modules, as Dagger's type definitions give them: each module's objects, with their constructors, functions, arguments and fields, and its enumerations                                                                                                                                                                                | no       |
| [`pkg/dagger/manifest`](pkg/dagger/manifest)           | Reads what a Dagger module's manifest, dagger-module.toml, says of the module: the name it gives its directory                                                                                                                                                                                                                                                                     | yes      |
| [`pkg/dagger/module`](pkg/dagger/module)               | Reads the identity of the Dagger module a function runs in, for a first-party check's receipt, which names the check's own code as the version of what judged, as the outcome package's convention says                                                                                                                                                                            | no       |
| [`pkg/dagger/name`](pkg/dagger/name)                   | Derives the names Dagger gives a module's parts from the module's own name                                                                                                                                                                                                                                                                                                         | yes      |
| [`pkg/dagger/skip`](pkg/dagger/skip)                   | Reads the functions a workspace's configuration skips: the check.skip, generate.skip and up.skip patterns of each module's entry in dagger.toml                                                                                                                                                                                                                                    | no       |
| [`pkg/markdown/table`](pkg/markdown/table)             | Writes Markdown tables as Prettier lays them out, so that a generator's table is one Prettier leaves alone, with no Prettier in the generator                                                                                                                                                                                                                                      | yes      |
| [`pkg/secret`](pkg/secret)                             | Names the Dagger secrets a run sets by what they hold, so values whose content differs never share a secret, and one value set twice in a run is one secret                                                                                                                                                                                                                        | no       |

<details><summary>go get modules/dagger/dagger/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/dagger/dagger/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT"
```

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

<details><summary>pkg/dagger/flag</summary>

Package flag names the flag dagger call makes of a function's argument, and says
which of those names Dagger's CLI has already taken for its own flags. dagger
call runs a function with an argument of a taken name only when nothing follows
the function's name: it stops at any flag or further function.

The taken names are those of the CLI's own command tree, hidden flags among
them, in taken.gen.go, which Source writes. The check that refuses a taken name
and the generator that names a tool's arguments after its flags both read them
here.

It rests on the case-conversion library Dagger's CLI names a flag with.

</details>

<details><summary>pkg/dagger/function</summary>

Package function lists the functions of a workspace's Dagger modules that are
marked as checks or as generators, and says where each is declared, for a
document that describes them.

Dagger names a function by its path, such as my-module/my-check, and gives no
source location, so Declarations reads the Go of a module for one. A module in
another language has none.

It rests on dagger/name and dagger/skip, and on the engine's tree package.

</details>

<details><summary>pkg/dagger/interfaces</summary>

Package interfaces reads the interfaces of a workspace's Dagger modules, as
Dagger's type definitions give them: each module's objects, with their
constructors, functions, arguments and fields, and its enumerations.

It rests on compatibility, whose types it returns, and dagger/toml.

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

<details><summary>pkg/markdown/table</summary>

Package table writes Markdown tables as Prettier lays them out, so that a
generator's table is one Prettier leaves alone, with no Prettier in the
generator.

Prettier pads each column to its widest cell, unless its proseWrap option is
never and a row is wider than its printWidth: that layout is not written here.

It rests on Go's text library, for the width of a character.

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
| [`dagger check dagger-validate/empty-directories`](cmd/validate/main.go#L39)          | fails when the workspace has an empty directory                               |
| [`dagger check dagger-validate/flags`](cmd/validate/flags.go#L40)                     | fails when an argument has the name of a flag Dagger's CLI has                |
| [`dagger check dagger-validate/planted`](cmd/validate/planted.go#L52)                 | fails when a check of this module misses a planted problem                    |
| [`dagger check dagger-validate/skips`](cmd/validate/skips.go#L35)                     | fails when a skip in dagger.toml names no function of its module              |
| [`dagger generate --generator=dagger-generate/config -y`](cmd/generate/config.go#L85) | records the workspace's modules, and the clients each imports, in dagger.toml |
| [`dagger generate --generator=dagger-generate/docs -y`](cmd/generate/docs.go#L69)     | lists the workspace's checks and generators in its Markdown files             |
| [`dagger generate --generator=dagger-generate/lock -y`](cmd/generate/lock.go#L38)     | moves dagger.lock to the newest of what it records                            |

<!-- END running -->
