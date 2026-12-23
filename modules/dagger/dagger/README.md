# dagger/dagger

<!-- BEGIN modules -->

| Module            | Path                           | What it is                                                                                                                                              |
| :---------------- | :----------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `dagger-generate` | [`cmd/generate`](cmd/generate) | A Dagger module that writes what a workspace records of its Dagger modules: Config records the modules, and the clients each imports, in dagger.toml    |
| `dagger-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's Dagger modules: their names, no empty directories, and that no two generators claim the same part of a file |

<!-- END modules -->

`dagger-generate` writes what a workspace records of its Dagger modules:
`dagger-generate/config` records the modules, and the clients each imports, in
`dagger.toml`. This repository's tool modules, and the pins of its Dagger CLI
and engine, are written by [`generate`](../../../.dagger/modules/generate), one
of its own modules, since they follow this repository's own record, templates
and pins.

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
`dagger/<module>/internal/dagger/clients/<client>`, and
`reconcile dagger-workspace` records the client in `dagger.toml`, then
`go-sdk/generate` writes its package. Config reads only a file's imports, so it
needs no package to exist yet.

## Library

<!-- BEGIN library -->

| Package                                                | What it does                                                                                                                                                                                                                                                                                                                                                                       | Plain Go |
| :----------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/argument`](pkg/argument)                         | Says where a tool module mounts a Dagger File, Directory or Secret it passes to its CLI, and how it passes the path: so a caller hands the CLI the value itself, identified by its content, rather than a path it must first arrange to exist in the CLI's container                                                                                                               | yes      |
| [`pkg/certificate`](pkg/certificate)                   | Makes the TLS certificates a run serves with, as Dagger values: each signs itself, so a client trusts the one certificate it is handed and nothing else, and none outlives the run it was made for                                                                                                                                                                                 | no       |
| [`pkg/dagger/compatibility`](pkg/dagger/compatibility) | Compares the interfaces of a workspace's Dagger modules, as Dagger's type definitions give them, and reports each change a caller of the older interface could break on: a removed or renamed module, object, function, field, argument or enum value; a changed argument, field or return type; an optional argument made required, or a new required argument; a changed default | yes      |
| [`pkg/dagger/flag`](pkg/dagger/flag)                   | Names the flag dagger call makes of a function's argument, and says which of those names Dagger's CLI has already taken for its own flags                                                                                                                                                                                                                                          | yes      |
| [`pkg/dagger/interfaces`](pkg/dagger/interfaces)       | Reads the interfaces of a workspace's Dagger modules, as Dagger's type definitions give them: each module's objects, with their constructors, functions, arguments and fields, and its enumerations                                                                                                                                                                                | no       |
| [`pkg/dagger/manifest`](pkg/dagger/manifest)           | Reads what a Dagger module's manifest, dagger-module.toml, says of the module: the name it gives its directory                                                                                                                                                                                                                                                                     | yes      |
| [`pkg/dagger/module`](pkg/dagger/module)               | Reads the identity of the Dagger module a function runs in, for a first-party check's receipt, which names the check's own code as the version of what judged, as the outcome package's convention says                                                                                                                                                                            | no       |
| [`pkg/dagger/name`](pkg/dagger/name)                   | Derives the names Dagger gives a module's parts from the module's own name                                                                                                                                                                                                                                                                                                         | yes      |
| [`pkg/dagger/skip`](pkg/dagger/skip)                   | Reads the functions a workspace's configuration skips: the check.skip, generate.skip and up.skip patterns of each module's entry in dagger.toml                                                                                                                                                                                                                                    | no       |
| [`pkg/secret`](pkg/secret)                             | Names the Dagger secrets a run sets by what they hold, so values whose content differs never share a secret, and one value set twice in a run is one secret                                                                                                                                                                                                                        | no       |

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
| [`dagger check dagger-validate/skips`](cmd/validate/skips.go#L35)                     | fails when a skip in dagger.toml names no function of its module              |
| [`dagger generate --generator=dagger-generate/config -y`](cmd/generate/config.go#L82) | records the workspace's modules, and the clients each imports, in dagger.toml |

<!-- END running -->
