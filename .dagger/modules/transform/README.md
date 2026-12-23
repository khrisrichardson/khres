# transform

One of the workspace's own modules: the generators that span every project, each
returning one diff over the whole Dagger workspace. Every other module lives
under the project it wraps, in [`modules`](../../../modules).

<!-- BEGIN generators -->

<details><summary>12 generators</summary>

| Generator                                          | What it does                                                             |
| :------------------------------------------------- | :----------------------------------------------------------------------- |
| [`transform/advisories`](advisories.go#L48)        | writes advisories.json, the workspace's known vulnerabilities            |
| [`transform/attributes`](attributes.go#L65)        | marks in .gitattributes each file a generator writes whole               |
| [`transform/crds`](main.go#L428)                   | regenerates every CustomResourceDefinition from its Go types             |
| [`transform/docs`](docs.go#L78)                    | writes the READMEs' reference tables from the code and the accepted list |
| [`transform/fix`](main.go#L509)                    | runs go fix in every Go module                                           |
| [`transform/floors`](floors.go#L40)                | raises every pin past its known vulnerabilities                          |
| [`transform/format`](main.go#L278)                 | runs the formatters of Go, TOML, shell and Markdown                      |
| [`transform/pins`](main.go#L104)                   | brings every pinned version in the workspace up to date                  |
| [`transform/registrations`](registrations.go#L104) | writes the one list of packages that register with the engine            |
| [`transform/replaces`](replaces.go#L37)            | writes each go.mod's replaces of the repository's own modules            |
| [`transform/tidy`](main.go#L460)                   | runs go mod tidy in every Go module that is not a Dagger module          |
| [`transform/update`](main.go#L367)                 | moves every Go module and dagger.lock to their newest dependencies       |

</details>

<!-- END generators -->

`transform/pins` runs every pin transformer the
[kustomize module](../../../modules/kubernetes-sigs/kustomize) finds, each on
the previous one's output, after those its module depends on, so one diff holds
every moved pin.

A pin moved to an image or GitHub release asset that its signature rule rejects,
such as a release published unsigned, stays where it was. `transform/pins` asks
[`cosign-validate`](../../../modules/sigstore/cosign)'s `unverified`, the
signature check's own verification, about each pin it moved, writes each
rejected one back, with the setters of its digest and asset name. The next run
asks again, so the pin moves once its release passes.

A pin moves only to a release published at least three days before the day
`transform/pins` runs: a compromised release is usually found and pulled within
days, so the floor keeps one out of the weekly upgrade. Each pin transformer
gets the cutoff and moves its pin to the newest release published by then, as
the [kustomize module](../../../modules/kubernetes-sigs/kustomize) describes.

`transform/pins`, `transform/update` and `transform/advisories` read the
network, so their output changes over time without any change to the repository.
They are the three generators without a stale check, and a reconcile runs them
only with `--network`, as
[`upgrade.yaml`](../../../.github/workflows/upgrade.yaml) does each week,
keeping one pull request of what moved.

`transform/advisories` writes [`advisories.json`](advisories.json), one section
for each source of advisories an ecosystem registers with the
[advisories package](../../../modules/khrisrichardson/khres/pkg/advisories): the
advisories of every package the workspace pins in that ecosystem, from its
database, with the database's revision, and what applying them offline needs.
The Go modules' source reads osv.dev, each advisory once, as the Go
vulnerability database's record when it has one, each fix resolved to a tagged
release, with the requirements of each fix's release; Wolfi's reads its security
database. A reviewer sees which advisories arrived as a diff of that file.
`transform/floors` reads only the file, so every reconcile runs it and its stale
check holds the workspace to it: each source raises each pin in its files out of
every range that affects it, a Go requirement to the smallest release that fixes
it, with what that release needs, and a Wolfi pin to the highest version that
fixes an advisory against it. Nothing moves down, replaced requirements and the
Dagger SDK are held, and on a tree already above every floor it changes nothing.
It owns no value it moves: each is a floor on a requirement `transform/update`
owns or a pin `transform/pins` owns, which the reconcile holds to rises, in the
order each value's kind registers. Neither generator names an ecosystem: each
reads the registered sources, which `advisories.go` imports until registrations
are generated. The nightly run writes the file from the network and applies it;
when a fix listed since raises a pin, it starts the upgrade, which commits both,
so a fix arrives the night its database lists it, as do the floors of a module
no go.mod required when the file was last written.

`transform/pins` prints a `pin` record in JSON for each pin it moves or holds:
its source, the release it was at and the one it moved to, and why. The reason
is the one its transformer reports: the newest release, the newest past the
floor, a release that fixes a known vulnerability, or a release another pin
names. A pin that stays is held: by its signature rule, which writes it back, or
by the floor, when the only newer releases are too new.
`transform/upgrade-notes` reads the records from a reconcile's log and writes a
Markdown table for each reason, which `upgrade.yaml` puts in its pull request.

`transform`'s `apply` moves pins to the versions a lookup report offers,
Renovate's `report.json` with each package named by its purl, as `pins.json`
writes it but for its version. It finds each pin by its marker, looks the new
version up at its source, and writes the version and what fixes its content
together, where they stand. A version that does not exist, whose tag names
another commit or digest than the report says, or that is not newer is refused.
So is an image or a release's file that the workspace's rule for who may sign it
rejects, and a pin written from a file of the workspace, as the engine's image
is from `dagger.toml`: the refusal names the file to change. An image's tag that
names no one release, such as `latest` or `3.20`, may keep its name and move its
digest; one that does, such as `v1.2.3`, may not.

A file of a GitHub release is downloaded and hashed, so its digest never comes
from the report alone. One whose bytes differ from what the report, GitHub or a
checksum file of the release says is refused. Where its name holds the version,
as `shellcheck-v0.12.0.linux.x86_64.tar.gz` does, the value that holds that name
moves with the pin.

A version the report holds back, with `pendingChecks`, as one released too
recently, moves no pin and is no fault. Renovate still lists such a version, so
the field is what says to wait.

Each pin is judged alone, so the others still move, and `apply` returns its
outcome beside its changes: read it first, since the changes hold only the pins
that moved. It moves the pins of a Git tag and its commit, the form of a tool
built from source, of an image and its digest, and of a release's file and its
digest; an update of another kind, a pin the report has no entry for, a download
that failed or was cut short, or a signature that could not be checked could not
run, and the outcome says so. So does a problem the report lists, which may be
of any pin. No generator or schedule runs it yet.

`transform/pins` reads `GITHUB_TOKEN` from the environment, as the module's
settings in [`dagger.toml`](../../../dagger.toml) name it, for the transformers
that call GitHub: `cli/cli` for its releases, and `git/git` to authenticate to
github.com remotes.

`transform/format` runs `golangci-lint fmt` on every hand-written Go file, taplo
on every hand-written TOML file, `shfmt -w` on every shell script, and, on
Markdown, shfmt on its shell blocks, then Prettier, and its stale check fails
when a committed file is not as the tool writes it.
[`gofumpt-transform`](../../../modules/mvdan/gofumpt) formats Go too, and
[`kustomize-transform`](../../../modules/kubernetes-sigs/kustomize) YAML. taplo
also covers `dagger.toml`, which Dagger rewrites when it registers a module, so
run the generator after one does. taplo uses its defaults in place of a
`.taplo.toml` it cannot read, and ignores a misspelled formatting option without
a word, so the generator first has taplo judge that file by taplo's own schema,
and fails on a setting the schema does not name. Files that `.gitattributes`
marks generated are left alone, including each module's `dagger-module.toml`,
which the SDK generator writes in its own layout and whose stale check covers
it.

`transform/update` upgrades the Go modules as the decision
[upgrades move only the edges chosen](../../../docs/decisions/0007-upgrades-move-only-the-edges-chosen.md)
says. `transform/fix` runs `go fix` in every Go module, Dagger modules included,
so a change to Go code, or a go directive an upgrade moves, gets its rewrites in
the same reconcile.

`transform/crds` runs `go generate`, with the pinned controller-gen on the
`PATH`, in each package that has a `//go:generate controller-gen` directive.

`transform/docs` writes each project README's tables of its modules, of the Go
packages of its `pkg` directory, and of the commands that run them, between
`BEGIN` and `END` markers, and draws the dependency graph of `modules/README.md`
from the clients `dagger.toml` records. It writes only between markers a README
holds, and adds none: `transform/layout` fails on a project without a README, or
whose README lacks a section the project can fill, and on a module that lies
outside the repository's layout.

[`reconcile`](../reconcile) runs these generators, with every other module's, to
a fixed point.
