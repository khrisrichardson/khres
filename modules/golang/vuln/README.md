<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# golang/vuln

<!-- BEGIN modules -->

| Module           | Path                                 | What it is                                                                                                                                                                                          |
| :--------------- | :----------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `govulncheck`    | [`cmd/govulncheck`](cmd/govulncheck) | A Dagger module for govulncheck, from the Wolfi package govulncheck pinned in pinned.go                                                                                                             |
| `vuln-transform` | [`cmd/transform`](cmd/transform)     | A Dagger module that keeps the vulnerabilities vuln-validate accepts to those that still need accepting                                                                                             |
| `vuln-validate`  | [`cmd/validate`](cmd/validate)       | A Dagger module that checks the workspace's Go code, every prebuilt tool binary, and every pinned Wolfi package, crate and npm tool for known vulnerabilities, with govulncheck and through osv.dev |

<!-- END modules -->

## OpenVEX

`openvex` runs `govulncheck -mode binary -format openvex` on a Go executable:
for each known vulnerability of a module the binary includes, whether its code
is reachable. One it includes but never calls is `not_affected`,
`vulnerable_code_not_in_execute_path`, which a scanner that reads only an SBOM's
versions cannot tell. govulncheck reads the binary, not whatever ships it, so it
names its product as unknown; `openvex` names the product it is given instead,
such as the image's `pkg:oci` purl, and the author, through the OpenVEX
project's own [`go-vex`](https://github.com/openvex/go-vex) types.

## Prebuilt binaries

Most tools come prebuilt: from Wolfi packages, or from a signed GitHub release.
Each was built with the Go and dependencies its packager chose, so
`vuln-validate/binaries/vulnerabilities` runs `govulncheck -mode binary` on each
binary, as its module installs it, and reads which vulnerable functions its
symbol table reaches. A reachable vulnerability that a tagged release fixes
fails: the binary is updated, or built here instead. One that only an untagged
commit fixes fails unless an OpenVEX statement of the workspace says the binary,
as `pkg:generic/<file name>`, is `not_affected`, and why. The check fails on
such a statement once a tagged release fixes the vulnerability.

An advisory may name no package of its module. Of a binary stripped of its
symbols, govulncheck then tells only that the module is in it, so the check says
that the binary may reach the vulnerability, and fails as it does for one the
binary reaches.

A release's `.zip` or tar, plain or compressed with gzip, bzip2, xz or zstd, is
unpacked, and each Go binary in it is judged by its own name. An archive inside
another isn't opened. A file of a kind that nothing here unpacks, such as a
`.deb` or a binary compressed alone as a `.gz`, could hold a binary that no scan
read, so its check could not run: pin another of the release's files.

What a binary in such an archive reaches doesn't fail the check, since it comes
from the project that released it, and the one thing to do is to take that
project's next release. The check's receipt names each archive and each binary
in it, with a note for each binary of how many known vulnerabilities it reaches
and which. An archive that can't be unpacked or scanned still fails, as could
not run. Two more notes name what was not judged, and fail nothing: an archive
with no Go binary in it, and the archives inside another, which aren't opened.
The second goes by the file's ending, so a zip by another name, such as a
`.jar`, isn't named. govulncheck takes a binary stripped of its symbols to reach
each advisory of a package in it, so the list can be longer than what the binary
calls.

Each pinned package is a check of its own, named by its Package URL without a
version, so a package keeps its name when its pin moves:

```bash
dagger check vuln-validate/binaries/vulnerabilities \
	--vuln-validate-prebuilt-package=pkg:apk/wolfi/git
```

A check reads its own package's pins and the statements, so moving one pin scans
one package. Whether any binary still needs a statement takes every package's
result: `vuln-validate/accepted-binaries` reads them all, and fails on a
statement that accepts what no binary reaches, or that gives no reason.

## Released images

The checks scan what the workspace builds now. Once it has a fix they no longer
tell of the images an earlier release published without it.
`vuln-validate released-images` scans those: it reads a GitHub release, the
latest unless a tag is given, takes its images from the provenance among its
files, each `*.intoto.jsonl`, and runs `govulncheck -mode binary` on each Go
binary in them.

```bash
dagger call vuln-validate released-images --repository=owner/name
```

It returns the release's tag, its images by digest, and each reachable
vulnerability, with its image, and the module and version that fix it when a
tagged release does. It fails when it has nothing to examine: no release, no
provenance, or an image with no Go binary. govulncheck reads Go binaries alone,
so it fails too on an image with an executable that is not one. No change to the
workspace can fix an image already published, so it is a function to call on a
schedule and not a check: a release built with the fix clears what it finds. It
reads images from a registry anyone can pull from, and does not verify their
signatures.

## The vulnerability database

govulncheck asks [vuln.go.dev](https://vuln.go.dev), so its verdict follows the
day as well as the commit, which is what a daily run wants. A check that decides
whether one change may land can scan with a database the workspace pins instead.
Go keeps its advisories in a Git repository, so a commit of it is such a pin:

```toml
[modules.vuln-validate.settings]
database = "https://github.com/golang/vulndb#<commit>:data/osv"
```

A directory laid out as
[the database's API](https://go.dev/security/vuln/database#api) describes works
too. One that is neither ends the check as could not run, since govulncheck
would read it as a database with no vulnerability. The receipt has the
database's digest, and when it was last modified if it says so, which Go's
repository does not.

Every scan by govulncheck uses it, of a module and of a binary. `vuln-transform`
takes the same setting: give it the same database, so what it drops is what the
checks no longer need accepted. The checks of packages, crates and npm tools ask
osv.dev either way.

## The planted vulnerability

A release of govulncheck that renames what a reader of its output looks for
would have that reader find nothing, which reads as code with no vulnerability.
So `vuln-validate/planted` runs the pinned govulncheck over a program that calls
a function one advisory of a planted database names, and not the function
another names. It fails unless the SARIF, JSON and OpenVEX readers each tell the
two apart. The advisories are `GO-0000-0001` and `GO-0000-0002`, of a year no Go
advisory has. The program and the database are made as the check runs, so no
scanner of the repository meets them. The JSON reader also refuses a stream of a
protocol version it does not know.

## What the checks judge by

`vuln-validate/packages`, `crates` and `npm` judge what the workspace pins and
locks. How depends on whether the workspace has an `advisories.json` at its
root, which
[`pins/advisories`](../../khrisrichardson/khres/cmd/pins#known-vulnerabilities)
writes:

- **With the file,** they judge by it and read no network, so a commit has the
  same verdict on any day. A note of the receipt says which day the file was
  written.
- **Without it,** they ask the databases as they run, so a commit that passed
  can fail the next day.

The file has to cover what they judge. For a package it was not asked about, or
a crate version whose locked crates it doesn't have, the check could not run: it
names each one, and still reports what it found in the others. Write the file
again:

```bash
dagger generate pins/advisories
```

A committed file knows nothing of a vulnerability published since. To hear of
those, have a scheduled run write the file in its own checkout first:

```bash
dagger generate -y pins/advisories
dagger check vuln-validate/packages vuln-validate/crates vuln-validate/npm
```

A workspace that has the file for `pins/floors` or `pins/held-fixes` already is
judged by it here too, so a schedule that runs these checks needs that first
command.

Without the file, each check of what is pinned asks the registry that
`registryUrls` of `update-policy.yaml` names in place of the public one, as
[the pins module](../../khrisrichardson/khres/cmd/pins/README.md#registries-of-your-own)
describes, and could not run when that one fails.

The checks of the workspace's own code and of prebuilt binaries don't read the
file. They run govulncheck, with the Go vulnerability database.

## Wolfi packages

`vuln-validate/packages` fails on a pinned Wolfi package with a vulnerability
that a later version fixes, as `advisories.json` says it, or, without that file,
[osv.dev](https://osv.dev) and Wolfi's
[security database](https://packages.wolfi.dev/os/security.json): both, since
each lists fixes that the other lacks, so when one can't be read, it could not
run. It compares versions in Wolfi's order. It fails until the pin moves, which
the weekly upgrade does, or a run of it by hand does at once. When Wolfi's index
has neither the version that fixes it nor a later one, no pin can move there:
the finding says so and which of the two lists it, whose record may be wrong.
One no version fixes yet, which Chainguard marks pending an upstream fix, does
not fail: no move clears it, and `vuln-validate/binaries` holds the Go binaries
among the package's files to what they reach.

## Crates

`cargo install --locked` builds a crate with exactly the dependencies the
`Cargo.lock` published in it locks. `vuln-validate/crates` judges every locked
version. `advisories.json` says what each pinned crate locks. Without it, the
check reads the `Cargo.lock` from the `.crate` crates.io serves, checked against
the SHA-256 in its index, and asks osv.dev. A vulnerability a later version of a
dependency fixes can only clear when a release of the crate locks it, so it
fails unless an OpenVEX statement says the crate, as `pkg:cargo/<name>`, is
`not_affected` by it, and why. The check fails on a new ID until a statement
names it, and on one the crate's dependencies no longer have.

## npm

An npm tool installs exactly what the `package-lock.json` beside its `pinned.go`
locks. `vuln-validate/npm` reads each such lock and judges every version it
locks from a registry, by `advisories.json` or, without it, by osv.dev, and by
the package's own name: an alias by the package it stands for, and one that
another package bundles like any other. A vulnerability a later version fixes
fails until the tool's `overrides` generator, which the weekly upgrade runs,
overrides the version with its fix, and the lock follows; a nightly run that
fails here starts that upgrade early. One the overrides cannot clear fails
unless an OpenVEX statement says a package the lock installs at its root, as
`pkg:npm/<name>`, is `not_affected` by it, and why. As for a crate, a statement
fails once the lock no longer has its vulnerability. A vulnerability no version
fixes yet does not fail, and a note of the receipt names it.

A malicious release fails whether or not a later version is there: one that a
record whose ID begins with `MAL-` affects, or one that a record names by its
version alone, with no range and no fix. `vuln-validate/crates` judges what a
crate locks the same way, with the same note.

Only a package from npm's own registry is judged. One from any other registry or
host can share its name with a public package, so no public database is asked
about it, and it takes none of that package's vulnerabilities. A note of the
receipt counts those packages and names each. A lock that has no others isn't
examined, and when no lock was, the check could not run.

A package is from where its lock's `resolved` says. When that is npm's own
registry, or isn't there, as under `omit-lockfile-registry-resolved`, it is from
the registry that the `.npmrc` beside the lock sets, for the package's scope or
for all: npm
[reads](https://docs.npmjs.com/cli/v11/configuring-npm/package-lock-json#packages)
`registry.npmjs.org` in a lock as whichever registry is set. A registry with a
`${VARIABLE}` in it counts as another one, and one set for a scope with a
variable in its name counts for every scope that no other line names. A registry
that a line whose whole key is a variable sets, or that only a user's own
`~/.npmrc` or the environment sets can't be seen here, so state it in the
project's `.npmrc`: otherwise the name of a private package can still be sent.

A mirror of npm's registry counts as npm's own once `update-policy.yaml`
[names it](../../khrisrichardson/khres/cmd/pins/README.md#mirrors-of-public-registries).

## Accepted

The checks read every OpenVEX document of the workspace, wherever it keeps them:
each JSON file whose `@context` is OpenVEX's, read with the OpenVEX project's
own [`go-vex`](https://github.com/openvex/go-vex). A `not_affected` statement
accepts its vulnerability for each product it names, and its impact statement,
or its justification, says why. A product with a version, as
`pkg:generic/tool@1.2.3`, is accepted at that version alone, so the statement no
longer holds once the pin moves. Statements of other statuses accept nothing.

One document is the workspace's own list, which `vuln-transform/accepted` keeps
and names in its `tooling` field, as below. Only there does a product without a
version count, and is accepted at each. Any other document may be a copy of
another project's, which means its own `tool` by `pkg:generic/tool`, so there a
product without a version accepts nothing, and its finding shows. A list that
you keep by hand needs that `tooling`, or a version for each product.

The version of a binary is known when it comes from a Wolfi package, or from a
GitHub release, whose tag is its version: `1.2.3`, `v1.2.3` and `tool/v1.2.3`
are all `@1.2.3`. At any other tag or address, only a product without a version
accepts for it.

The checks fail on a statement of that list that no longer holds. What any other
document says isn't judged. A workspace that accepts nothing needs no document:
`crates`, `npm` and `binaries` run without one. `accepted-binaries`, which
judges the statements, refuses to run then, so leave it out.

`vuln-transform/accepted` drops what no longer holds from each document whose
`tooling` field, the one OpenVEX has for how a document is made, is
`vuln-transform/accepted` and nothing more. Any other, such as one that a
project publishes about its own products, it leaves as it is. It fails rather
than drop a field of a document that OpenVEX doesn't define. It runs
`vuln-validate`'s `pruned`, which reads the same scans as the checks. A binary
leaves a statement once no binary reaches its vulnerability or a tagged release
fixes it, a crate or npm tool once its locked dependencies no longer have it,
and the statement goes once it names no product. A document it changes takes its
next `version` and a `last_updated`, as the specification asks. Like the checks
it judges by `advisories.json` when there is one, and it keeps every statement
about a crate or an npm tool while a package of that kind was not judged, as one
that the file lacks or that is from another registry than npm's own. Where the
workspace pins nothing of a kind, the checks of that kind refuse to run, but
`pruned` takes it as one with no vulnerability, so its statements go. For the
binaries it reads the network, so the weekly upgrade's networked reconcile runs
it. It never adds a statement: accepting a vulnerability takes a person, and a
reason.

Its output follows the vulnerability databases, so leave its stale check out of
a plain `dagger check`, in `dagger.toml`:

```toml
[modules.vuln-transform]
check.skip = ["accepted/stale"]
```

`vuln-validate`'s `accepted` renders what the documents accept as a Markdown
table, for any README that holds a `vulnerabilities` region.

## Library

<!-- BEGIN library -->

| Package                        | What it does                                                                                                                                                                                                                | Plain Go |
| :----------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/prebuilt`](pkg/prebuilt) | Finds the packages whose prebuilt binaries a workspace pins, each Wolfi package and each file of a GitHub release, and registers them with the engine's discovery as a collection, each an item a check runs for on its own | no       |
| [`pkg/vex`](pkg/vex)           | Finds a workspace's OpenVEX documents by their JSON-LD context, wherever the workspace keeps them, and reads and writes them with the OpenVEX project's own Go library                                                      | no       |
| [`pkg/vulnjson`](pkg/vulnjson) | Reads the output of govulncheck -format json: a stream of messages, one JSON object each, of which it reads the findings, and from each advisory whether it names the packages it is of                                     | yes      |

<details><summary>go get modules/golang/vuln/pkg/prebuilt</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/golang/vuln/pkg/prebuilt@$COMMIT" \
	"$at/cli/cli@$COMMIT" \
	"$at/golang/go/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT" \
	"$at/khrisrichardson/khres/pkg@$COMMIT" \
	"$at/kptdev/krm-functions-catalog/pkg@$COMMIT" \
	"$at/kubernetes-sigs/kustomize@$COMMIT" \
	"$at/yaml/go-yaml/pkg@$COMMIT"
```

</details>

<details><summary>go get modules/golang/vuln/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/golang/vuln/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT"
```

</details>

<details><summary>pkg/prebuilt</summary>

Package prebuilt finds the packages whose prebuilt binaries a workspace pins,
each Wolfi package and each file of a GitHub release, and registers them with
the engine's discovery as a collection, each an item a check runs for on its
own.

It rests on the engine's discovery and tree packages, on the pins package, which
reads the workspace's pins by their markers, and on the package that names a
release's file. It reads a tree.Tree, with no Dagger in it.

</details>

<details><summary>pkg/vex</summary>

Package vex finds a workspace's OpenVEX documents by their JSON-LD context,
wherever the workspace keeps them, and reads and writes them with the OpenVEX
project's own Go library. It registers them with the engine's discovery, as a
stand-in a declaration reads, and the part of them a generator may claim, their
statements, so the engine knows nothing of OpenVEX. It reads too what
govulncheck writes with -format openvex: WithProduct names what ships the binary
in it, and Restates tells whether an attested document already states the same.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                   | What it does                                                                          |
| :---------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------ |
| [`dagger call govulncheck --help`](cmd/govulncheck)                                       | lists the functions of `govulncheck`                                                  |
| [`dagger call vuln-transform --help`](cmd/transform)                                      | lists the functions of `vuln-transform`                                               |
| [`dagger call vuln-validate --help`](cmd/validate)                                        | lists the functions of `vuln-validate`                                                |
| [`dagger check vuln-validate/accepted-binaries`](cmd/validate/binaries.go#L214)           | fails when a statement accepts for a binary what no pinned one reaches                |
| `dagger check vuln-validate/binaries/vulnerabilities`                                     | fails when a binary of the package reaches a known, unaccepted vulnerability          |
| [`dagger check vuln-validate/crates`](cmd/validate/crates.go#L73)                         | fails when a pinned crate locks a malicious release or one that a later version fixes |
| `dagger check vuln-validate/modules/vulnerabilities`                                      | fails when the module's code reaches a known vulnerability                            |
| [`dagger check vuln-validate/npm`](cmd/validate/npm.go#L71)                               | fails when an npm tool locks a malicious release or a version that a later one fixes  |
| [`dagger check vuln-validate/packages`](cmd/validate/packages.go#L60)                     | fails when a pinned Wolfi package has a vulnerability a later version fixes           |
| [`dagger check vuln-validate/planted`](cmd/validate/planted.go#L84)                       | fails when a check of this module misses a planted vulnerability                      |
| [`dagger generate --generator=govulncheck/version -y`](cmd/govulncheck/main.go#L443)      | writes version.json: the first of --version, -version and version                     |
| `dagger generate --generator=govulncheck/wolfi-lock -y`                                   | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins,                  |
| [`dagger generate --generator=vuln-transform/accepted -y`](cmd/transform/accepted.go#L55) | drops from the OpenVEX documents what no longer needs accepting                       |

| Package                     | Pinned by               | Verified by                                    | Value       |
| :-------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `pkg:apk/wolfi/govulncheck` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `1.11.0-r0` |

<!-- END running -->
