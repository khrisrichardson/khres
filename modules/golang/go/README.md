<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# golang/go

<!-- BEGIN modules -->

| Module        | Path                           | What it is                                                                                                                                                                                                                                                                                                                |
| :------------ | :----------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `go-generate` | [`cmd/generate`](cmd/generate) | A Dagger module of Go's generators for the workspace: the go.mod a new module starts from, what go mod tidy, go fix and the repository's own modules call for in each, and the newest releases of what they require                                                                                                       |
| `go-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's Go modules with the Go toolchain: their tests, with the race detector, a reason beside every replace directive, the go directive of each library module, that no commit builds from a directory outside the repository, and that a build the checks run includes each Go file |
| `golang`      | [`cmd/golang`](cmd/golang)     | A Dagger module for the Go toolchain, from pinned Wolfi packages on the wolfi module's build-base layer, with shared module and build caches and one method per go subcommand                                                                                                                                             |

<!-- END modules -->

The build-base layer is for the race detector's cgo. The tool module is named
`golang`, not `go`, because the Go SDK names the `dagger/go` dependency it gives
every module `go`, and the two would clash.

Its `build-version` reads the Go that built a binary, from the build information
Go embeds in it.

```bash
dagger call golang --source=. with-work-dir --path=path/to/module test \
	with-exec --args=./... stdout
```

## The workspace's Go modules

`go-generate` writes what the workspace's Go modules need:

- `modules` starts the `go.mod` and `go.sum` of a hand-written Dagger module
  that has none.
- `replaces` has each `go.mod` replace the repository's other modules it builds
  with by their directories, for a repository that does not publish them. One a
  Go file imports counts before the `go.mod` requires it, so tidying can add the
  requirement. It owns only the replaces below the comment it writes. Any other
  replace, as of a dependency by a fork in the repository, stays as it is, and a
  module that it replaces gets no second one. To leave one of your own modules
  to the generator, delete the replace you wrote. Write your own outside its
  block, since it drops what it finds there and didn't write.
- `tidy` runs `go mod tidy` in every Go module but the Dagger modules, which
  `go-sdk/generate` tidies.
- `fix` runs `go fix` in every Go module, Dagger modules included, so a change
  to Go code, or a newer go directive, gets its rewrites.
- `update` moves the direct requirements of every Go module to their newest
  releases, as the decision
  [upgrades move only the edges chosen](../../../docs/decisions/0007-upgrades-move-only-the-edges-chosen.md)
  says.

`move-to` does what `update` does with versions chosen elsewhere: it moves the
requirements it is given, each to the version given, and leaves the others where
they are. A workspace that moves its requirements so sets `movedElsewhere`, and
`update` then changes nothing:

```toml
[modules.go-generate.settings]
movedElsewhere = true
```

[First steps and the weekly run](../../../docs/first-steps.md) shows the two
together.

`go-generate/held` proves it: on a planted module that requires an old release,
neither `tidy` nor `update` may move the requirement, and `update` without the
setting must.

`generate.skip` would leave the requirements with no generator they belong to,
and a reconcile refuses one that raises a requirement no other owns, as
`pins/floors` does past a known vulnerability.

```bash
dagger generate go-generate/tidy -y
```

Dagger builds each module from its own `go.mod`, `go-generate` among them. So
after a package gains an import of another of the repository's modules, write
the replaces before running Dagger. Without them, `go mod tidy` looks for the
imported module where it would be published: it fails on a new module, and takes
the last published copy of an old one in place of the one in the checkout. The
[`replaces`](cmd/replaces) command writes them with Go alone, and a `go.work` of
every module lets it build while its own `go.mod` lacks one:

```bash
GOWORK="$(mktemp -d)/go.work"
export GOWORK
go work init
go work use -r .
go run ./modules/golang/go/cmd/replaces
```

`update` reads the module proxy, so its output changes over time with no change
to the workspace: leave its stale check out, and run it when an upgrade is
wanted:

```toml
[modules.go-generate]
check.skip = ["update/stale"]
```

It moves a requirement only to a version that is old enough, since a compromised
release is usually found and pulled within days. The age is that of the whole
workspace, which `minimumReleaseAge` states at the top of `update-policy.yaml`,
at its root, and 3 days where nothing does:

```yaml
minimumReleaseAge: 7 days
```

A rule under `packageRules` may state another age for its own requirements. The
ranges and approvals that rules state are for
[`pins`](../../khrisrichardson/khres/cmd/pins), and `update` follows none. The
age is no setting of the module, and Dagger says nothing of one in `dagger.toml`
that the module does not have.

With no Go module to work on, they change nothing. A formatter's generator fails
there instead, but here `modules` may be writing the first `go.mod` at the same
time.

`fix` writes the files that `gofumpt-transform` and `golangci-lint-transform`
format, and `tidy`, `replaces` and `update` write the same `go.mod` files.
[`reconcile`](../../khrisrichardson/khres/cmd/reconcile) runs each on what the last
wrote. A plain `dagger generate` runs them at once, and when two of them change
one file, it refuses with `conflict between changesets` and writes nothing.
There, run them one at a time.

## Fetching modules first

A step that runs the code it judges, as go test does, should not also have to
download modules: what can reach the module proxy can reach anything. So
`golang` can fetch them in a step of its own. `modules` returns what
`go mod download` fetches for the Go module in the working directory, from a
step that holds its go.mod, go.sum and go.work files and no source.
`with-modules` gives them to the commands that follow, which then download none:

```go
g := gotool.New(gotool.GolangOpts{Source: source}).WithWorkDir("path/to/module")
g = g.WithModules(g.Modules())
```

A command that needs a module that was not fetched fails and names it. Each
command unpacks what it needs into an empty directory on the engine's disk,
which is not kept.

The checks of `go-validate`, `golangci-lint-validate` and `vuln-validate` that
load a module's packages do so. `go-validate/directives` does not need to: it
reads only go.mod and go.sum files. None of this cuts a check's network: a
program a test runs can still reach it.

## Private modules

Go asks its public proxy and checksum database about every module it does not
have, by name. `with-private` names those it must never ask about, as
`GOPRIVATE` does. It also takes a directory of them, laid out as a Go module
proxy serves them, for a build that can't reach their hosts, or should hold no
credentials for them:

```text
example.com/team/app/@v/v1.2.0.info
example.com/team/app/@v/v1.2.0.mod
example.com/team/app/@v/v1.2.0.zip
```

A version that is not in the directory is fetched from the module's own host. Go
checks each zip against `go.sum`. A `.ziphash` beside one is ignored, since Go
would trust it in place of the zip.

The modules whose checks load a module's packages take both as settings:
`go-validate`, `golangci-lint-validate`, `vuln-validate`,
`go-licenses-validate`, `exp-validate`, `tools-validate`, `importvet-validate`
and `codeql-action-validate`:

```toml
[modules.go-validate.settings]
private = "example.com/team"
privateModules = "./private"
```

`go-generate` and `transform` take only `privateModules`, and read the names
from [`update-policy.yaml`](../../khrisrichardson/khres/cmd/pins/README.md). The
checks don't read that file, or each change to an update rule would run every
test again. So name the same modules in both. Each fails when the directory
holds a module that is not named. `controller-gen-transform`,
`importvet-transform` and `talos-transform` read the names there too, and take
no directory.

`go-generate/update` leaves a requirement on a module the directory holds at its
version; `go-generate move-to` moves it to another one held there. It asks any
other private module's own host for the newest version, and fails when that host
does not answer.

Dagger's own Go SDK, which builds each Dagger module, uses none of these
settings.

## A module proxy of your own

Go reads modules from `proxy.golang.org`, and checks those that `go.sum` does
not have yet by `sum.golang.org`. `with-module-proxy` names others, in the forms
of Go's own `GOPROXY` and `GOSUMDB`. A list, `|` in place of `,`, `direct` and
`off` mean what they mean to Go:

```yaml
env:
  GOPROXY: https://go.example.com/mirror
  GOSUMDB: sum.golang.org https://sum.example.com
```

The generators and the lookups read these two from
[`update-policy.yaml`](../../khrisrichardson/khres/cmd/pins/README.md#go-modules).
The checks take them as settings, as they do the private modules, so write the
same values in both:

```toml
[modules.go-validate.settings]
moduleProxy = "https://go.example.com/mirror"
checksumDatabase = "sum.golang.org https://sum.example.com"
```

- `go.sum` still says what each module must hold, whatever proxy it is from.
- With no `direct` or public proxy in the list, no other host is asked, not even
  when the proxy fails.
- An address with a user or a password is refused, since both files are
  committed. The error doesn't repeat it, but Dagger's log shows each setting of
  a check as it is written.
- Go asks the module proxy for the checksum database first, and the database's
  own host when the proxy doesn't serve it. Where that host can't be reached,
  use a proxy that serves it, or name the address of another one after the
  database's name.
- `GOSUMDB: off` is accepted. A new requirement is then taken as the proxy gives
  it. `pins/update-policy`, `lookup-requirements` and `apply-requirements` say
  so in a note.

`private` modules are read from their own hosts all the same. A tool module's
own install of its tool reads none of this.

## Tests that did not run

go test passes when a test was skipped, and when one never started, as when a
`TestMain` exits early. `go-validate/modules/test` says of each package which
tests were skipped, in its report, and passes too, since a skip can be right.
With `everyTest`, each such test is a finding:

```toml
[modules.go-validate.settings]
everyTest = true
maySkip = ["example.com/app/integration.TestCluster"]
```

`maySkip` names the tests that may skip all the same, and one that no longer
skips is a finding too.

A Go module with no test file has nothing for `go test` to run, so
`go-validate/modules` does not list it. Deleting a module's last test file drops
the module from the list; it does not fail. In a workspace where no Go module
has a test file, the check refuses to run. It also refuses to judge a module
whose test files are all left out of the build, as behind a tag, since `go test`
then passes with nothing run.

The check runs every test, without `-short`. A seed input a fuzz target skips is
not a skipped test, nor is a benchmark, or an example that does not say what it
prints, which go test only compiles.

## Local overrides

To try a change to a dependency, a `go.mod` replaces it with a checkout beside
this one, or a `go.work` uses both. That works on one machine, so committed, it
breaks the build for everyone else. `go-validate/local-paths` fails when a
`replace` or `use` directive in HEAD's commit names a directory outside the
repository:

```text
replace example.com/lib => ../../lib // fails, from a go.mod one directory down
replace example.com/lib => ../lib    // passes: a directory of this repository
```

It never reads the working tree, so an override passes there until it is
committed. An absolute path fails wherever it leads.

golangci-lint's `gomoddirectives` can refuse local replaces too, but only all of
them, with those between a repository's own modules.

## Files no build includes

A build constraint, a `//go:build` line or a name such as `x_windows.go`, can
leave a file out of a build, and the `go` command says nothing of it. The checks
build for the engine's platform with no tags of their own, so a file for another
platform, or behind a tag, may not compile while every check passes.
`go-validate/build-constraints` fails when no build includes a file, and names
its constraint. That holds for a test file too: `go test` passes a package whose
tests are all behind a tag, and `go-validate/modules/test` refuses such a run
only when no test of the whole module ran.

A repository that keeps such files declares the builds they are for, each as a
platform, the `go` command's flag for tags, or both:

```toml
[modules.go-validate.settings]
builds = ["windows/amd64", "-tags=integration", "darwin/arm64 -tags=e2e"]
```

The check then runs `go vet` for each build, without cgo, on every package with
a file only that build includes. That compiles the package and its tests, and
runs none of them. A build that includes no file the checks leave out is a
finding too.

Files the `go` command ignores by design are no finding, nor is one marked
`//go:build ignore`.

## Fuzzing

`go-validate/modules/test` runs the seed inputs of each fuzz target, the same
ones every time. `fuzz` has go test make new ones, for as long as it is given:

```bash
dagger call go-validate fuzz --each=30s
```

It returns a table of the workspace's targets: how long each was fuzzed, how
many inputs it was given, and how many reached code none before them had. When a
target fails, `fuzz` fails with the input and the file to add it as, which makes
it a seed that `modules/test` runs from then on. A target that was given no
input is one that could not run, never a pass.

`fuzz` is no check, since what it finds depends on how long it looks. Run it on
a schedule, with a `--nonce` of its own for each run.

## Library

<!-- BEGIN library -->

| Package                                  | What it does                                                                                                                                                                                                                                                                                                                                                                         | Plain Go |
| :--------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/build`](pkg/build)                 | Builds a Go command from another project's source                                                                                                                                                                                                                                                                                                                                    | no       |
| [`pkg/build/steps`](pkg/build/steps)     | Says which go commands build a Go command from source, for whatever runs them                                                                                                                                                                                                                                                                                                        | yes      |
| [`pkg/cbom`](pkg/cbom)                   | Writes a cryptography bill of materials (CBOM) of a Go executable: the cryptographic algorithms and protocols it can run, as CycloneDX 1.6 cryptographic-asset components, each provided by the Go module that implements it                                                                                                                                                         | yes      |
| [`pkg/cutoff`](pkg/cutoff)               | Says by when a release must have been published for a Go module's requirement to move to it, as the workspace's update policy states: a compromised release is usually found and pulled within days, so nothing moves to one that is too new                                                                                                                                         | no       |
| [`pkg/directive`](pkg/directive)         | Checks the go directives of a repository's Go modules against `decision://a-library-names-the-oldest-go-its-dependencies-allow`: a library module, one another module of the repository requires, names the oldest Go its dependencies allow, and no older than the oldest supported Go release at its first patch, so a consumer on any Go that its dependencies admit can build it | yes      |
| [`pkg/fetch`](pkg/fetch)                 | Reads over Go's net/http, sending a request that is safe to repeat again, with backoff, when it fails on the way, so a read survives a dropped connection or a busy server                                                                                                                                                                                                           | yes      |
| [`pkg/golist`](pkg/golist)               | Reads the output of go list -json: one JSON object per package, as the go command writes it                                                                                                                                                                                                                                                                                          | yes      |
| [`pkg/install`](pkg/install)             | Installs on the host, with no container, the tools whose modules build them from source: the commit the module pins, with the go commands the module builds it with, so the binary is the one the module runs                                                                                                                                                                        | no       |
| [`pkg/module`](pkg/module)               | Holds Go's concepts of a Dagger workspace: its Go files, go.mod and go.sum files, by GoSources, GoMods, GoSums and GoModFiles; its Go modules, each go.mod outside a vendor directory as go work use -r finds them, with GoModules and GoModulesIn, and Each and EachChange to run a step in each at once; and GoLayout, where its Go code lies                                      | no       |
| [`pkg/private`](pkg/private)             | Says which Go modules a workspace keeps private, so that no public host is asked about one: not a module proxy, a checksum database or a database of vulnerabilities                                                                                                                                                                                                                 | yes      |
| [`pkg/proxy`](pkg/proxy)                 | Reads where a workspace has the go command read modules, and which checksum database it checks them by, in place of Go's public hosts                                                                                                                                                                                                                                                | yes      |
| [`pkg/registration`](pkg/registration)   | Finds the Go packages of a tree that register with a registry: those whose init function calls one of the registry's functions, as a database/sql driver registers itself                                                                                                                                                                                                            | yes      |
| [`pkg/replaces`](pkg/replaces)           | Writes the replaces of a repository's own Go modules, from any tree                                                                                                                                                                                                                                                                                                                  | no       |
| [`pkg/roots`](pkg/roots)                 | Reads the root certificates of registries in the layout of Docker's certs.d, and trusts each for the one host that it is named with, beside the usual ones                                                                                                                                                                                                                           | yes      |
| [`pkg/vulnerability`](pkg/vulnerability) | Registers with the advisories package the source of the known vulnerabilities of the Go modules a workspace requires: their records from osv.dev, each vulnerability once, as the Go vulnerability database's record when there is one, and the requirements of each release that fixes one, so a floor raises go.mod offline                                                        | no       |

<details><summary>go get modules/golang/go/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/golang/go/pkg@$COMMIT" \
	"$at/google/osv.dev/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>go get modules/golang/go/pkg/install</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/golang/go/pkg/install@$COMMIT" \
	"$at/alpinelinux/apk-tools@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/wolfi-dev/os/pkg@$COMMIT" \
	"$at/wolfi-dev/os/pkg/install@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>pkg/build</summary>

Package build builds a Go command from another project's source.

It is a Go package, not a function of the golang module, so the modules that
call it hold the one build between them and no other module's bindings change
with it.

</details>

<details><summary>pkg/build/steps</summary>

Package steps says which go commands build a Go command from source, for
whatever runs them. What runs them in different places from one definition
builds the same binary.

</details>

<details><summary>pkg/cbom</summary>

Package cbom writes a cryptography bill of materials (CBOM) of a Go executable:
the cryptographic algorithms and protocols it can run, as CycloneDX 1.6
cryptographic-asset components, each provided by the Go module that implements
it.

It reads the executable, not its source. Go's linker keeps only the functions a
program can reach, so a function in the binary's symbol table is one it can run,
and a table maps the packages, types and generic instantiations that implement
cryptography to what they implement. A generic instantiation names its type
arguments, which is how an ECDSA over P-256 is told from one over P-384. The
linker keeps every method of a type that is converted to an interface whose
method of the same name is called, so what it keeps can be more than what a
program calls. So does Go's FIPS 140-3 module, whose packages each register a
self-test of their algorithm, which runs when FIPS 140-3 mode is on. A thin
wrapper whose functions are all inlined leaves no symbol, but the package it
wraps keeps the algorithm's own code, such as a block function or assembly,
which is not inlined.

What a binary decides at run time, such as an AES key's size or which TLS cipher
suites a connection negotiates, has no symbol of its own, so the CBOM names the
algorithm without it.

A package of a cryptography module that the table does not classify fails the
CBOM, which would otherwise be wrong without saying so, and a test fails when a
Go release adds one.

</details>

<details><summary>pkg/directive</summary>

Package directive checks the go directives of a repository's Go modules against
\`decision://a-library-names-the-oldest-go-its-dependencies-allow\`: a library
module, one another module of the repository requires, names the oldest Go its
dependencies allow, and no older than the oldest supported Go release at its
first patch, so a consumer on any Go that its dependencies admit can build it.
Every other module names the pinned toolchain's version.

Library modules are found from the require and replace directives of the
repository's go.mod files, never from a path: a module another requires by its
path, or that another replaces a requirement with by its directory.

</details>

<details><summary>pkg/golist</summary>

Package golist reads the output of go list -json: one JSON object per package,
as the go command writes it.

It tells which packages and imports are a command's own, from its main module
and any module a replace points at a directory, and which come with its
dependencies, and which of a module's packages depend on a given one.

</details>

<details><summary>pkg/install</summary>

Package install installs on the host, with no container, the tools whose modules
build them from source: the commit the module pins, with the go commands the
module builds it with, so the binary is the one the module runs.

It is a Go module of its own, so what only reads Go code does not depend on what
fetches a repository.

It rests on the build's steps, the pins, and the host's runner.

</details>

<details><summary>pkg/module</summary>

Package module holds Go's concepts of a Dagger workspace: its Go files, go.mod
and go.sum files, by GoSources, GoMods, GoSums and GoModFiles; its Go modules,
each go.mod outside a vendor directory as go work use -r finds them, with
GoModules and GoModulesIn, and Each and EachChange to run a step in each at
once; and GoLayout, where its Go code lies.

It states the workspace's Go modules as collections, each module an item a check
runs for on its own, and registers them with the engine's discovery: Packages,
each module as loading its packages reads it, and Tests, each with a test, as
its tests read it. It registers too the stand-ins for the files Go's own rules
name, Embeds, the files the Go packages embed, Compiled, what they are built
from beside their Go files, and Files, every file of the Go modules, and states
PackageFiles, what loading the workspace's Go packages reads. It holds too the
parts of a go.mod and go.sum a generator may own, GoRequires, GoReplaces, Tidy
and WorkspaceReplaces, the replaces of the repository's own modules by their
directories, and registers their constructors with the declaration package, so a
declaration may name them; and GoSDK, what the generator of Dagger's Go SDK
declares, which it registers with the declarations package, since the SDK has no
source in the workspace to declare it.

It rests on the engine's declaration, declarations, discovery, tree and
dagger/toml packages. Its finders read a tree.Tree; declaration brings in the
Dagger SDK, and GoModules and EachChange take Dagger's types.

</details>

<details><summary>pkg/private</summary>

Package private says which Go modules a workspace keeps private, so that no
public host is asked about one: not a module proxy, a checksum database or a
database of vulnerabilities.

The workspace's update policy names them, as Renovate's env option does, in the
form of the go command's own GOPRIVATE.

</details>

<details><summary>pkg/proxy</summary>

Package proxy reads where a workspace has the go command read modules, and which
checksum database it checks them by, in place of Go's public hosts.

The workspace's update policy says so, as Renovate's env option does, in the
forms of the go command's own GOPROXY and GOSUMDB.

</details>

<details><summary>pkg/registration</summary>

Package registration finds the Go packages of a tree that register with a
registry: those whose init function calls one of the registry's functions, as a
database/sql driver registers itself. A program has what a package registers
only when it imports the package, so a program that reads a registry imports
each registrant, and Registrants finds them, so that list is found rather than
written by hand. Readers finds the packages that read a registry, by the
functions they read it through, and Importers the packages that import one,
directly or not, so the programs that need every registrant are found too.

It reads Go's source, with go/parser, and Go's modules, with modfile: it rests
on tree for the files, and on nothing else of the workspace.

</details>

<details><summary>pkg/replaces</summary>

Package replaces writes the replaces of a repository's own Go modules, from any
tree. The modules are not published, and Go reads no replace but the main
module's, so each go.mod replaces every other module it builds with by its
directory.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                               | What it does                                                                    |
| :------------------------------------------------------------------------------------ | :------------------------------------------------------------------------------ |
| [`dagger call go-generate --help`](cmd/generate)                                      | lists the functions of `go-generate`                                            |
| [`dagger call go-validate --help`](cmd/validate)                                      | lists the functions of `go-validate`                                            |
| [`dagger call golang --help`](cmd/golang)                                             | lists the functions of `golang`                                                 |
| [`dagger check go-generate/held`](cmd/generate/held.go#L57)                           | fails when a generator moves a requirement that movedElsewhere leaves to others |
| [`dagger check go-validate/build-constraints`](cmd/validate/build_constraints.go#L75) | fails when no build the checks run includes a Go file                           |
| [`dagger check go-validate/changes`](cmd/validate/changes.go#L45)                     | fails when go fmt's changes hold more or less than it wrote                     |
| [`dagger check go-validate/directives`](cmd/validate/directives.go#L52)               | fails when a Go module's go directive is not the one its kind calls for         |
| [`dagger check go-validate/local-paths`](cmd/validate/local_paths.go#L49)             | fails when HEAD's commit builds from a directory outside the repository         |
| [`dagger check go-validate/modules/test`](cmd/validate/main.go#L198)                  | fails when a test fails in the Go module, or its tests could not run            |
| [`dagger check go-validate/planted`](cmd/validate/planted.go#L68)                     | fails when a check of this module misses a planted problem                      |
| [`dagger check go-validate/replaces`](cmd/validate/replaces.go#L36)                   | fails when a replace directive in any go.mod has no reason                      |
| [`dagger generate --generator=go-generate/fix -y`](cmd/generate/fix.go#L37)           | runs go fix in every Go module                                                  |
| [`dagger generate --generator=go-generate/modules -y`](cmd/generate/main.go#L115)     | writes the go.mod and go.sum of each hand-written module that has none          |
| [`dagger generate --generator=go-generate/replaces -y`](cmd/generate/replaces.go#L30) | writes each go.mod's replaces of the repository's own modules                   |
| [`dagger generate --generator=go-generate/tidy -y`](cmd/generate/tidy.go#L40)         | runs go mod tidy in every Go module that is not a Dagger module                 |
| [`dagger generate --generator=go-generate/update -y`](cmd/generate/update.go#L75)     | moves every Go module's direct requirements to their newest releases            |
| [`dagger generate --generator=golang/bindings -y`](cmd/golang/bindings.go#L40)        | regenerates commands.gen.go from the pinned go                                  |
| `dagger generate --generator=golang/wolfi-lock -y`                                    | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins,            |

| Package                 | Pinned by               | Verified by                                    | Value       |
| :---------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `pkg:apk/wolfi/git`     | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `2.98.0-r0` |
| `pkg:apk/wolfi/go-1.27` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `1.27.5-r0` |

<!-- END running -->
