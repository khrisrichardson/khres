<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# generate

This repository's tool-module generators: `tool` writes a tool module for a CLI,
and `generate/tools`, `generate/pins` and `generate/installs` keep every tool
module written from its record, `tool.yaml`, and the current templates.
`generate/engine` pins the workspace's Dagger CLI and engine to one release,
through the same pins, and `generate/inventory` writes
[`pins.json`](../../../pins.json), a CycloneDX bill of materials of every pin
and the places that hold it. It is this repository's own module, in
`.dagger/modules` beside [`validate`](../validate), which checks the same
record, because the record, the templates, the pins and the module tree they
write are this repository's conventions, not Dagger's. The record type and its
readers stay library code, in [`dagger/dagger`](../../../modules/dagger/dagger).
Once a second repository generates its own tool modules, the generators become
library code that takes the layout as a parameter, and move back under
`modules/`.

Its `tool` function turns a CLI into a tool module. By default, the module
installs a Go CLI the first way that qualifies:

1. **Wolfi**: the Wolfi package of the latest release, named after the CLI or
   after it and its major version, such as `tool-3`, built with a Go no older
   than this workspace's. It skips the build and carries Wolfi's dependency
   fixes.
2. **Release**: the latest GitHub release's `<bin>-linux-amd64` and
   `<bin>-linux-arm64` assets, each with a Sigstore bundle and all with digests,
   signed keyless by a workflow of the repository at that tag, which the
   generator verifies for each asset it pins. The module installs on the pinned
   digest alone.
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

- A CLI whose own packages import cobra, kingpin or kong, as `go list` reads
  them at the pinned commit, gets a bindings generator, with one method per
  subcommand. Any other CLI is flag-based, and gets `run`, `check` and `changes`
  instead.
- Every Wolfi package its `pinned.go` pins, so a CLI that runs another program,
  such as `git`, gets it from one pin there.
- `pinned`, which returns the version it pins, so a module that must build
  against the same one reads it there rather than pinning it again.
- For a new project, a README saying what the tool is, where it comes from and
  how the module installs it. Say there what the tool is for here; a project
  that already has a README keeps it.

```bash
dagger call generate tool --repo=github.com/example/tool \
	--pkg=cmd/tool --project=modules/example/tool -y
```

`tool` writes the module's `tool.yaml`, what it was asked for and what it found,
and its `pinned.go`, the versions it resolved. A module that installs Wolfi
packages also starts with an empty `apk.lock.json`, which its own generator
fills. For `--branch`, `tool` also adds the project's `git/git` Transformer,
which moves the pin along the branch rather than to the newest tag. The rest
follows from them, each from the generator that owns it: `generate/tools` writes
the module from its record, with the `dagger-module.toml`, `go.mod` and README a
new module starts from; `dagger-generate/config` records it in `dagger.toml`;
`go-sdk/generate` writes its SDK code; and its own generator writes its
bindings, or for an npm CLI, its lockfile.

| Argument                              | Meaning                                                                                                                                                                                                                                |
| :------------------------------------ | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--repo`                              | The CLI's Git repository, e.g. `github.com/example/tool`                                                                                                                                                                               |
| `--pkg`                               | Its main package, relative to the repository root. The nearest `go.mod` above it is the module it is built in, so `replace` directives are honored                                                                                     |
| `--tag`                               | The tag to pin; by default the newest release, SemVer without a pre-release                                                                                                                                                            |
| `--branch`                            | A branch to pin in place of a tag: the commit at its head, built from source                                                                                                                                                           |
| `--project`                           | Required: the directory of the CLI's project here, e.g. `modules/example/tool`, which holds its README and Transformers, with the module in `cmd/<name>`                                                                               |
| `--name`                              | The binary and module name; by default the last element of `--pkg`                                                                                                                                                                     |
| `--about`                             | What the CLI is, as a phrase after its name in the module's description, e.g. `the example CLI`                                                                                                                                        |
| `--framework`                         | `cobra`, `kingpin`, `kong` or `flag`; by default the one the CLI's own packages import, or `flag` when they import none of them                                                                                                        |
| `--depth`                             | How many subcommand levels the bindings cover; 3 by default                                                                                                                                                                            |
| `--silent-when-clean`                 | For a flag CLI that exits zero when it has findings: `check` fails when the CLI prints anything                                                                                                                                        |
| `--findings-exit-codes`               | The statuses a flag CLI exits with when it ran and found something, such as `1`; `check` takes any other but 0 to mean it could not run                                                                                                |
| `--findings-exit-codes-documentation` | Required with `--findings-exit-codes`: the https URL of the CLI's own documentation of them                                                                                                                                            |
| `--install`                           | `auto` (the default), or `wolfi`, `release` or `source`, which must qualify, or `npm`                                                                                                                                                  |
| `--npm-package`                       | For `--install=npm`, the npm package that publishes the CLI                                                                                                                                                                            |
| `--args`                              | A flag CLI's default arguments, such as `./...`, when it is called with none                                                                                                                                                           |
| `--go-runtime`                        | For a flag CLI that reads Go code, such as a linter: it runs in the Go toolchain, with the source mounted, which it needs to load packages                                                                                             |
| `--packages`                          | Packages the CLI runs with besides itself, such as `git`: Wolfi packages, or npm packages for an npm CLI, each pinned in `pinned.go`                                                                                                   |
| `--environment`                       | Environment variables the CLI runs with, each `KEY=VALUE`, such as one that turns off its check for a newer release                                                                                                                    |
| `--transformer-file`                  | For `--branch`, the YAML file, relative to `--project`, its Transformer is written to when no file of the project holds one of its kind yet                                                                                            |
| `--flag-types`                        | The Dagger types of flags whose type a Cobra CLI does not declare, or declares wrong, each `[verbs ]--flag=Type[:ENV SOURCE]`, e.g. `sign --key=Secret`; `None` leaves a flag out, as one that takes a secret only on the command line |
| `--docker-config`                     | For a CLI with subcommands that logs in to registries as Docker does: the module takes a Docker `config.json` as a secret                                                                                                              |

## Writing a module from its record

A module's `tool.yaml` records `tool`'s arguments, and what it resolved from
them that only the network can say again, such as the Wolfi package's binary
path. `generate/tools` writes every recorded module from it and the current
templates, so a template change affects every module, not only the next one. It
writes what the templates own for good, the Go sources and `.gitignore`, the
layout of `tool.yaml` itself, rewritten from the same record, and a
`.gitattributes` that marks each of those files `linguist-generated`, so a
reviewer can tell them from the module's hand-written files. A new module also
gets what it starts from, where it is missing: a `dagger-module.toml`, which the
SDK fills in, a tidied `go.mod` and `go.sum`, which dependency updates move, and
its project's README. It leaves `pinned.go` to the pin transformers. Its stale
check fails on a module that drifted from its templates.

A module pins what it installs as Go constants in its `pinned.go`, each marked
with its package, as `const gitPin = "2.56.1-r4" // pin: pkg:apk/wolfi/git`. Its
code names the constants, so it imports no package to read its own pins, and the
pin transformers move them where they stand. `generate/pins` writes a
`lock.gen.go` beside them, which lists by name the Wolfi packages they pin, as
apk add takes them, and the release assets a tool module installs. A depguard
rule in `.golangci.yml` holds every module to that: only a check, a pin
transformer, this module's generator, and a module that reads other pins than
its own import the pins package.

A record's framework can go stale without a template change: a later release of
the CLI may move to another one, and the version a module installs can move
without `tool` writing it again. `validate/frameworks`, one of this repository's
own checks in [`.dagger/modules/validate`](../validate), asks this module's
`framework` to read the CLI's imports again at the version `pinned.go` pins, as
`tool` did, and fails on a record that names another framework. The record model
and the rule that names a framework from imports live in
[`pkg/cli`](../../../modules/khrisrichardson/khres/pkg/cli).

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

Wolfi has packages for Linux alone, so a module that installs one also builds
the same release from source, for a host that runs macOS. The package's pin
stays the only one: `generate/installs` writes `elsewhere` in the record for the
release that the pinned package ships, with the commit the package's SBOM says
Wolfi built it from, the variables that build set to the release, the commit or
a date, and `floors` of its own. The build is made in a checkout of the
release's tag, as Wolfi's is, so Go records the release in the binary too. It
refuses a package whose binary isn't Go's, is of another command, was built with
other build tags or records the release in neither way. It refuses a release
whose tag names another commit than the SBOM, or than the record it wrote
before. `validate/elsewhere` finds, with no network, a record that a moved pin
left behind, or one with no such build.

The form `tool` chooses can go stale too. `generate/installs` reads the network,
so the weekly upgrade's reconcile runs it. It chooses the form again at the
release `pinned.go` pins, for each module whose record doesn't mark the form
`named`. `tool` marks it so when it is asked for a form by `--install`. Installs
holds a prebuilt form to one more test: a Wolfi package or release asset whose
binary reaches a vulnerability that a tagged release fixes doesn't qualify, as
`vuln-validate`'s `fixes` finds them. The module then builds from source, and
`pinned.go` says why above its pin. Once the prebuilt form qualifies again it
comes first, so the module goes back to it, and the floors and the reason go
with the source pin. A form is judged at the pinned release even when a later
one is out, since the release-age floor holds a pin behind the latest on
purpose.

A build from source passes the same test by its `floors`. Installs scans its
binary and raises each module the findings name to the version that fixes it,
until a scan names no more. It starts from no floors each time, so one the
pinned release no longer needs goes. It scans every build from source: a CLI
with no prebuilt binary gets floors, and so does one whose build was asked for
by name or follows a branch, which keeps its form. The build it scans is the one
the module runs, since both call golang/go's
[`build`](../../../modules/golang/go/pkg/build) package.

Installs owns the record's `install` field and which pins `pinned.go` holds, as
`pins.PinLines` grants: it may add or drop a pin, but the pin transformers own
the value of every pin it keeps:

```yaml
cli:
  repo: github.com/golang/tools
  pkg: cmd/deadcode
framework:
  flag: # or cobra, kingpin or kong, with a depth
    args: [-test, ./...]
    goRuntime: true
    silentWhenClean: true
install:
  source: # or wolfi, with apk and binPath, or release: {}
    module: .
    main: ./cmd/deadcode
```

A CLI that is `silentWhenClean` exits 0 whatever it finds, so its module's
`Check` reads what it prints. Standard output is findings. With none, a line on
standard error means it could not run, unless `harmless` lists how the line
starts and the reason it leaves nothing out.

## The engine

The modules target the Dagger release `targetVersion` in `dagger.toml` names,
and a CLI and engine of another release may not speak to them, so the version
lives there alone. `generate/engine` writes every value whose setter names
`dagger.toml`, in any YAML file of the workspace: the release's engine image by
digest, resolved from the registry, and its CLI archive for each platform by
SHA-256, from Dagger's published checksums, which CI's and the dev container's
installs verify the archive against. Each step that runs
[`.github/actions/dagger`](../../../.github/actions/dagger) takes both as
inputs:

```yaml
cli: v1.0.0-beta.32@sha256:ca856b5e… # pin: pkg:github/dagger/dagger?file_name=dagger_v*_linux_amd64.tar.gz # kpt-set: ${dagger.toml}@${dagger.toml@linux/amd64}
engine: registry.dagger.io/engine:v1.0.0-beta.32@sha256:ac2122a6… # pin: pkg:oci/engine?repository_url=registry.dagger.io/engine # kpt-set: registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest}
```

A step whose inputs lack those setters fails the generator, since a value
written by a generator but read as written by hand invites an edit the next run
reverts. So does a value whose purl names another package than the generator
writes there, such as another platform's archive. An upgrade is one edit, to
`targetVersion`, and CI and the dev container follow it. Dagger signs neither
the engine image nor the CLI, so the digests fix them without proving who built
them. Its stale check fails when a pin names another release.

CI and the dev container set `DO_NOT_TRACK=1`, so the CLI sends Dagger no usage
telemetry; set it in your own shell to do the same. The tool modules turn off
their own checks for a newer release where they make one: syft's and grype's
through the `env` of their `tool.yaml`, and npm's through
`--no-update-notifier`.
