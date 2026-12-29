<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# transform

One of the workspace's own modules: the generators that span every project, each
returning one diff over the whole Dagger workspace. Every other module lives
under the project it wraps, in [`modules`](../../../modules).

<!-- BEGIN generators -->

<details><summary>6 generators</summary>

| Generator                                         | What it does                                                                  |
| :------------------------------------------------ | :---------------------------------------------------------------------------- |
| [`transform/advisories`](advisories.go#L55)       | Advisories writes advisories.json, the workspace's known vulnerabilities      |
| [`transform/attributes`](attributes.go#L44)       | Attributes marks in .gitattributes each file a generator writes whole         |
| [`transform/docs`](docs.go#L76)                   | Docs writes the READMEs' reference tables from the code and the accepted list |
| [`transform/floors`](floors.go#L42)               | Floors raises every pin past its known vulnerabilities                        |
| [`transform/pins`](main.go#L136)                  | Pins brings every pinned version in the workspace up to date                  |
| [`transform/registrations`](registrations.go#L58) | Registrations writes the one list of packages that register with the engine   |

</details>

<!-- END generators -->

`transform/pins` moves the pins in two steps, `lookup` and then `apply`, which
can each be run alone, as below. The lookup finds the version of each pin and
writes a report. `apply` confirms each version in the report at its source, and
writes it.

The lookup runs every pin transformer the
[kustomize module](../../../modules/kubernetes-sigs/kustomize) finds, each on
the previous one's output, after those its module depends on, over a copy of the
workspace. What they write there is only read, so one report covers every pin.

`transform/pins` moves every pin that has a new version or none at all. When a
pin could not be looked up, when `apply` could not confirm one, or when a source
does not have what the report says, it fails, and its error names each. A pin
that is held is no failure, and the others still move.

A pin whose new image or GitHub release asset its signature rule rejects, such
as a release published unsigned, is held. The lookup asks
[`cosign-validate`](../../../modules/sigstore/cosign)'s `unverified`, the
signature check's own verification, about each pin that would move. A pin whose
new version its publisher withdrew, as npm deprecates and crates.io yanks, is
held too, and so is one whose publisher withdrew every version. The next run
asks again, so the pin moves once its release passes.

A pin moves only to a release published at least `releaseAgeDays` days before
the day `transform/pins` runs, 3 unless set: a compromised release is usually
found and pulled within days, so the floor keeps one out of the weekly upgrade.
A release with no known date waits too. Each pin transformer gets the cutoff and
moves its pin to the newest release published by then, as the
[kustomize module](../../../modules/kubernetes-sigs/kustomize) describes. To
wait a week:

```toml
[modules.transform.settings]
releaseAgeDays = 7
```

`update-policy.yaml`, at the workspace's root, says which releases each pin may
move to, and why. Its rules have the names and meanings of
[Renovate](https://docs.renovatebot.com/configuration-options/#packagerules)'s,
and a later one overrides an earlier one that matches the same pin:

```yaml
packageRules:
- description: Version 2 has no generator.
  matchDepNames:
  - pkg:github/example/tool
  allowedVersions: "< 2.0.0"
```

A rule matches its pins by the purls their markers write, `matchDepNames`, or
their files, `matchFileNames`, each exact or a pattern with `*` and `**`. It
states a SemVer range or `"*"`, `allowedVersions`; whether pre-releases count,
`ignoreUnstable: false`; the days a release waits, `minimumReleaseAge: 7 days`;
that a release with no known date may move the pin,
`minimumReleaseAgeBehaviour: timestamp-optional`; or that no release moves the
pin until someone approves it, `dependencyDashboardApproval: true`.
`transform/pins` fails on any other option, on a rule or a name that no pin
matches, and on two rules that tell apart pins of one source, since it looks a
source up once. A pin whose setter names a Transformer follows that alone, but
for whether it waits for approval.

A pin that waits for approval is looked up as any other, and `apply` and
`transform/pins` leave it where it is, a fix for a vulnerability included. That
is for a pin a step of the workspace's own moves, or one a person should.

Some pins are right only together, such as the `k8s.io` modules, or a chart and
its images. `groupName` puts the pins of a rule in a group, and `apply`,
`apply-requirements` and `transform/pins` then move each of them or none:

```yaml
- description: These are released together.
  matchDepNames:
  - pkg:golang/k8s.io/*
  groupName: kubernetes
- description: This one has no releases.
  matchDepNames:
  - pkg:golang/k8s.io/kube-openapi
  groupName: null
```

A group is judged across the whole workspace, and `matchFileNames` or a later
rule with another name, or `null`, leaves a pin out. There are two kinds:

- **At one version.** The pins move to the newest version that every one of them
  can move to, or stay. A `v` before the version makes no difference. A pin that
  is behind the others may catch up.
- **At different versions.** The pins stay when one of them has a newer version
  it can't move to: it is too young, unsigned, withdrawn or unreadable, or it
  waits for approval. A pin that is up to date holds nothing back, and neither
  does a version that the policy leaves out. To hold a whole group, write the
  rule for all of its pins.

A group whose pins are at one version now is of the first kind. Two settings of
`transform` in `dagger.toml` say otherwise: `oneVersionGroups` names groups that
must be at one version, and `apply` reports one that has come apart, while
`anyVersionGroups` names those that need not be.

A security fix goes first. `transform/floors` raises the one pin that needs it,
even where that takes a group apart, since it reads no source and can't tell
which versions the others have. The next `apply` moves the others to that
version, or reports the group when `oneVersionGroups` names it.

Each held pin names the one that holds it, and why. The pins of markers and the
requirements of `go.mod` files are applied apart, so a group that has both is
judged as two. A family whose modules are released one by one, as the AWS SDK
for Go, is no group: of many modules, one is nearly always too young.

Renovate reads no date of a new commit of a Git branch, nor of a new archive
from a host outside GitHub, so `lookup-with-renovate` reads them itself. A
branch's pin moves to the newest commit that is old enough by its commit date,
which its committer writes. An archive has the date that the package which reads
its host registers, as CodeRabbit's does its `Last-Modified`. Where nothing
dates it, the pin waits, and is reported as held for want of a release date,
unless a rule says that it may move without one. A rule of
`minimumReleaseAge: 0 days` leaves it nothing to wait for. An image waits for
its build date instead, which `apply` reads.

A rule may hold until a day, which `matchJsonata` states in this one form:

```yaml
- description: Version 2.1 fixes the generator, and is due in May.
  matchDepNames:
  - pkg:github/example/tool
  matchJsonata:
  - "$now() < '2027-06-01'"
  allowedVersions: "< 2.0.0"
```

This one holds to the end of 31 May, in UTC. From 1 June the lookups, `apply`,
`apply-requirements` and `transform/pins` go by the rules before it.
`transform/floors` and `transform/held-fixes` follow it until someone removes
it, since what they write or find must not change by itself.

A caller finds the rules whose day has passed in the field `passed` of what a
lookup returns, one a line, empty when there is none. They change neither its
outcome nor its report.

A pin that no rule gives a range moves to patches only, those with the major and
minor version it is at. One at no such version stays where it is, as an APK, a
GitHub Action pinned by its commit alone and `latest` do, and so do two pins of
one source at different versions. `transform/lookup` and the upgrade's pull
request name each pin its policy holds and the version it is held from, so a pin
that should follow every release needs a rule with `allowedVersions: "*"`.

`transform/pins` and `transform/advisories` read the network, as
[`go-generate/update`](../../../modules/golang/go) and
[`dagger-generate/lock`](../../../modules/dagger/dagger) do, so their output
changes over time without any change to the repository. Their stale checks are
off, and a reconcile runs them only with `--network`, as
[`upgrade.yaml`](../../../.github/workflows/upgrade.yaml) does each week,
keeping one pull request of what moved.

`transform/advisories` writes `advisories.json` at the workspace's root, one
section for each source of advisories an ecosystem registers with the
[advisories package](../../../modules/khrisrichardson/khres/pkg/advisories): the
advisories of every package the workspace pins in that ecosystem, from its
database, with the database's revision, and what applying them offline needs.
The Go modules' source reads osv.dev, each advisory once, as the Go
vulnerability database's record when it has one, each fix resolved to a tagged
release, with the requirements of each fix's release; Wolfi's reads its security
database. The file also names every package it was asked about, so one with no
known vulnerability differs from one that nobody looked up. A reviewer sees
which advisories arrived as a diff of that file. `transform/floors` reads only
the file, so every reconcile runs it and its stale check holds the workspace to
it: each source raises each pin in its files out of every range that affects it,
a Go requirement to the smallest release that fixes it, with what that release
needs, and a Wolfi pin to the highest version that fixes an advisory against it.
Nothing moves down, replaced requirements and the Dagger SDK are held, and on a
tree already above every floor it changes nothing. It owns no value it moves:
each is a floor on a requirement `go-generate/update` owns or a pin
`transform/pins` owns, which the reconcile holds to rises, in the order each
value's kind registers. Neither generator names an ecosystem: each reads the
registered sources, which `advisories.go` imports until registrations are
generated. The nightly run writes the file from the network and applies it; when
a fix listed since raises a pin, it starts the upgrade, which commits both, so a
fix arrives the night its database lists it, as do the floors of a module no
go.mod required when the file was last written.

A rule of `update-policy.yaml` holds a floor too: a pin stays when the rule's
range leaves the fix out or the pin waits for approval, and so does one whose
fix would move another past its rule. It still takes the part of the fix that
the rules allow. Any range but `"*"` holds every fix of a Wolfi pin, since a
range cannot be read for an APK's version. With no rule, a pin takes its fix,
across a major version too.

`transform/held-fixes` fails and names each fix held that way: the pin, its
vulnerabilities, the version that fixes them and the rule. A pin of a package
that `advisories.json` was not asked about, as one a change just added, ends it
as "could not run", as does a workspace without the file: write the file again
with `dagger generate transform/advisories`. The check reads no network, but new
advisories can make it fail on a change that has nothing to do with them. A
workspace can skip it where changes land, in `dagger.toml`:

```toml
[modules.transform]
check.skip = ["held-fixes"]
```

and call it on a schedule, where it exits with a failure as the check does:

```console
dagger call transform held-fixes
```

`transform/pins` prints a `pin` record in JSON for each pin it moves or holds:
its source, the release it was at and the one it moved to, and why. The reason
is the one its transformer reports: the newest release, the newest past the
floor, a release that fixes a known vulnerability, or a release another pin
names. A pin that stays is held: by its signature rule, by its publisher, who
withdrew the new version or every version, or by the floor, when the only newer
releases are too new or have no known date. `transform/upgrade-notes` reads the
records from a reconcile's log and writes a Markdown table for each reason,
which `upgrade.yaml` puts in its pull request.

`transform`'s `lookup` says of every marked pin whether it is current, and
changes nothing. It is the first step of `transform/pins`, so it says what that
would do: `dagger call transform lookup report export --path report.json`. The
report is Renovate's `report.json`, the form `apply` reads. A pin held for its
release's age or by its signature rule has the version held back, with
`pendingChecks` set and the reason in `prBodyNotes`. One whose publisher
withdrew every version has that in `deprecationMessage`. One whose source could
not be read has a warning that says why, and never reads as current: the others
are reported, and the outcome is could not run.

`transform`'s `lookup-with-renovate` answers the same question with
[Renovate](../../../modules/renovatebot/renovate), and returns the same report.
It gives Renovate each marked pin and what `update-policy.yaml` says of it, one
run for each registry, all at once. A registry that refuses, as one over its
limit does, costs its own pins, each with a warning that says what it answered,
and no others. It reads no Transformer, so a policy that one states is not
applied, and it judges no signature: `apply` does.

`transform`'s `compare-lookups` runs both, has `apply` judge what each offers,
and returns a Markdown table of every pin the two come to different versions of,
with why. It lists a pin that only one knows a newer version of, or that one
could not look up, as well. The rules whose day has passed follow, so someone
sees that they can go. `upgrade.yaml` puts it in its run's summary before it
moves anything.

`transform`'s `lookup-requirements` has Renovate look up every module that a
`go.mod` requires directly, each held to what `update-policy.yaml` says of it: a
rule names one by its purl, as `pkg:golang/golang.org/x/mod`. Renovate chooses
among the versions Go lists, which leaves out the ones a module's authors
withdrew. The report is Renovate's `report.json`, by `go.mod`. A new major
version is reported and held, since it is another module by another path. A
requirement that a `replace` directive reads from a directory is listed and not
looked up.

`transform`'s `apply-requirements` moves them to the versions that report
offers, each judged as `apply` judges a pin: the newest that
`update-policy.yaml` allows, once Go lists it. `go-generate`'s `move-to` then
has Go move them, tidy every module and set its go directive. A module that
moves may require another at a newer version than that one is to be at, as one
the policy holds. Then nothing moves, and `reason` names both. A workspace that
uses it sets `movedElsewhere` for `go-generate`, whose `update` then moves none:
`update` reads no report, and none of the policy's rules.

A refusal does not fail the call of either: a run with a pin or a requirement
refused has the `outcome` `findings`, one that could not judge them all has
`could not run`, and `dagger call` exits 0. A job that applies a report should
read `outcome` and fail on anything but `clean`.

A workspace names its private Go modules in `update-policy.yaml` too, as
Renovate's own [`env`](https://docs.renovatebot.com/configuration-options/#env)
option does, in the pattern form of Go's `GOPRIVATE`:

```yaml
env:
  GOPRIVATE: example.com/team,*.example.net
```

No public host is then asked about a module whose path starts so.
`lookup-requirements` skips it and stays clean, `apply-requirements` leaves it
to whatever else moves it, `transform/advisories` looks up no vulnerability of
it, and `go-generate` has Go read it from its own host, or from the directory
that the `privateModules` setting names. The checks that download modules take
the list as
[a setting of their own](../../../modules/golang/go/README.md#private-modules).
Dagger's Go SDK, which tidies the Dagger modules, does not read it.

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

A GitHub Action, or a Dagger module that a `dagger.toml` installs, is pinned by
its commit alone, so `apply` reads the tags of its repository: the new commit
must be one that a tag of a newer version names, and what the pin uses must
still be at its path there. When it moved or was removed, none of the
repository's pins move, and the refusal names the path. A forge may serve a
fork's commit under the name of the repository it came from, and one that no tag
names is refused. So is a move whose order is unknown, as when no tag with a
version names the pinned commit. The commit pinned of a branch, with the
branch's name before it or, in a `dagger.toml`, in its marker, moves only
forward along it, to one the branch holds and that comes after the pinned one,
so a rewritten branch is refused. All of this is asked of Git, and of no forge's
API.

A file of a GitHub release is downloaded and hashed, so its digest never comes
from the report alone. One whose bytes differ from what the report, GitHub or a
checksum file of the release says is refused. Where its name holds the version,
as `shellcheck-v0.12.0.linux.x86_64.tar.gz` does, the value that holds that name
moves with the pin.

A version the report holds back, with `pendingChecks` or among the
`pendingVersions` of another, as one released too recently, moves no pin and is
no fault. `apply` names each such pin in `held`, with the version it waits for
and why, beside its outcome, which stays clean. In a report of `transform`'s own
`lookup` that covers a pin its update policy holds, with the range of the
policy.

A report may offer a pin several versions, as Renovate does when it keeps
patches, minor and major releases apart. The pin moves to the newest that
`update-policy.yaml` allows and that is not too new. Each newer one is in
`held`, with the rule that keeps the pin from it. The policy is read as
`transform/pins` reads it, so a pin no rule gives a range takes patches alone. A
workspace without the file allows every version. A pin whose Transformer is
explicit takes the one version a report offers; with several, `apply` cannot
tell which that Transformer allows, so the pin stays and the run could not judge
it. One whose rule says `dependencyDashboardApproval: true` stays whatever the
report offers, each version of it in `held` with the rule's description.

Renovate knows when a release was published only where its source says so, which
few image registries do, so `apply` reads the build date a new image states in
its config, linux/amd64's for one of several platforms. That date is the
publisher's own word. An image dated after the floor's cutoff, that of
`releaseAgeDays` or of the pin's `minimumReleaseAge` in `update-policy.yaml`,
waits, and so does one with no known date, as a reproducible build that writes
1970-01-01. Such a pin is in `held` too. A tag that names no one release, such
as `latest`, moves as published, since it keeps no older build to wait on. Of
any other pin `apply` takes the report's word: what `lookup` and
`lookup-with-renovate` hold for its age stays, and a report from elsewhere that
offers a version without its date moves the pin.

An image that waits gives way to an older version the report offers. For a pin
that takes patches alone, that is any newer patch. Another is offered only the
newest patch of each minor release, so past 1.1.1, if it waits, comes the newest
1.0 and never 1.1.0.

Each pin is judged alone, so the others still move, and `apply` returns its
outcome beside its changes: read it first, since the changes hold only the pins
that moved. It moves the pins of a Git tag and its commit, the form of a tool
built from source, of a branch and its commit, of the commit of a GitHub Action
or a Dagger module, of an image and its digest, and of a release's file and its
digest; an update of another kind, a pin the report has no entry for, a download
that failed or was cut short, or a signature that could not be checked could not
run, and the outcome says so. So does a problem the report lists, which may be
of any pin. `transform/pins` takes none of the moves then.

`transform/pins` reads `GITHUB_TOKEN` from the environment, as the module's
settings in [`dagger.toml`](../../../dagger.toml) name it, for the transformers
that call GitHub: `cli/cli` for its releases, and `git/git` to authenticate to
github.com remotes.

No generator here formats files. Each formatter has a module of its own:
[`gofumpt-transform`](../../../modules/mvdan/gofumpt) and
[`golangci-lint-transform`](../../../modules/golangci/golangci-lint) for Go,
[`shfmt-transform`](../../../modules/mvdan/sh) for shell,
[`dprint-transform`](../../../modules/dprint/dprint) for TOML,
[`kustomize-transform`](../../../modules/kubernetes-sigs/kustomize) for YAML,
and [`prettier-transform`](../../../modules/prettier/prettier) for Markdown.

`transform/docs` writes each project README's tables of its modules, of the Go
packages of its `pkg` directory, and of the commands that run them, between
`BEGIN` and `END` markers, and draws the dependency graph of `modules/README.md`
from the clients `dagger.toml` records. It writes only between markers a README
holds, and adds none: `validate/layout` fails on a project without a README, or
whose README lacks a section the project can fill.

[`dagger-generate/docs`](../../../modules/dagger/dagger) writes a table of
checks or generators wherever a README marks a place for one.

[`reconcile`](../reconcile) runs these generators, with every other module's, to
a fixed point.
