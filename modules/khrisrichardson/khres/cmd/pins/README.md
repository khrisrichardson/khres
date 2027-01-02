<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# pins

A Dagger module for any workspace. It looks up what is newer than the versions a
workspace pins and moves the pins there, and it raises them past their known
vulnerabilities. A pin is a version with a `# pin: pkg:…` marker beside it, in
any YAML, Go, TOML or HCL file or shell script, or above it in a Dockerfile or a
unit of systemd, or a direct requirement of a `go.mod`.

<!-- BEGIN generators -->

<details><summary>3 generators</summary>

| Generator                                       | What it does                                                                             |
| :---------------------------------------------- | :--------------------------------------------------------------------------------------- |
| [`pins/advisories`](advisories.go#L61)          | Advisories writes advisories.json, the workspace's known vulnerabilities                 |
| [`pins/floors`](floors.go#L43)                  | Floors raises every pin past its known vulnerabilities                                   |
| [`pins/server-versions`](serverversions.go#L50) | ServerVersions keeps each client library at or behind the server that the workspace pins |

</details>

<!-- END generators -->

<!-- BEGIN checks -->

<details><summary>8 checks</summary>

| Check                                               | What it does                                                                              |
| :-------------------------------------------------- | :---------------------------------------------------------------------------------------- |
| [`pins/advisories-age`](advisoriesage.go#L54)       | AdvisoriesAge fails when advisories.json was written more than 14 days ago                |
| [`pins/advisories-edited`](advisoriesedited.go#L75) | AdvisoriesEdited fails when advisories.json says what no source of advisories did         |
| [`pins/held-fixes`](heldfixes.go#L88)               | HeldFixes fails when update-policy.yaml keeps a pin from the fix of a known vulnerability |
| [`pins/markers`](markers.go#L41)                    | Markers fails when a pin's marker cannot be read                                          |
| [`pins/planted`](planted.go#L58)                    | Planted fails when a check of this module misses a planted problem                        |
| [`pins/update-policy`](updatepolicy.go#L65)         | UpdatePolicy fails when update-policy.yaml has a rule that no pin or requirement matches  |
| `<generator>/stale`                                 | Fails when the generator would change a committed file                                    |

</details>

<!-- END checks -->

To set it up in a repository of your own, follow
[first steps and the weekly run](../../../../../docs/first-steps.md). This
document has each part in full.

## Moving pins

`lookup` finds the newest version each pin may move to and writes a report.
`apply` confirms each version in the report at its source, and writes it:

```bash
dagger call pins lookup report export --path report.json
dagger call pins apply --report report.json changes export --path .
```

A workspace states its settings in its `dagger.toml`. A lookup needs a GitHub
token for the actions and releases it asks GitHub about. Without one it can't
look those up, and ends as "could not run". The token needs no permission:

```toml
[modules.pins.settings]
githubToken = "env://GITHUB_TOKEN"
```

A registry of images that wants a login, or that allows more with one, as Docker
Hub does, is given a Docker configuration, the `config.json` that `docker login`
writes:

```toml
[modules.pins.settings]
dockerConfig = "file:///home/reader/.docker/config.json"
```

Each registry gets its own login and no other's. The file must hold the logins
themselves: one whose `credsStore` or `credHelpers` leaves them to a program is
refused, and [`docker-config`](../../../../docker/cli/cmd/docker-config) writes
one from a user name and a password. A registry has one login for all of its
repositories, so a file with two for one, or with an entry that holds none, is
refused too. Without a login, or with a wrong one, a pin of a registry that
wants one is reported as one that could not be looked up, never as current.

The lookup asks a registry of images by `https` alone, so a pin of one that
serves only plain `http` is not looked up. `apply` and its signature check may
ask a registry on `localhost` or a private IP address over plain `http`, but
never one with a login or a root here. A registry whose certificate is of an
authority of your own needs
[that authority's root](#a-registry-with-a-certificate-of-your-own).

An npm package, a crate, a Python or a Wolfi package may be of another registry
than the public one. Its marker says so by the purl's `repository_url`, as in
`pkg:npm/tool?repository_url=https://npm.example.com`. The public registries are
not asked about it, since somebody else may have a package of that name there.
So it is judged by no advisory, and is reported as one that could not be looked
up, unless it is an npm package and there is
[a token for its registry](#a-private-npm-registry). A rule with
[`enabled: false`](#what-a-pin-may-move-to) says that something else moves it. A
`download_url` at another host than the public registry's counts the same. A
`vcs_url` says only where the source of a package is, and changes nothing about
where the pin is looked up.

A registry may be on a private network: each run may ask the one host that its
markers name. When a registry leads the lookup to another host at an internal
address, by a redirect or for a token, the field `internalHosts` beside the
report names both. The lookup is no less clean for it, but a public registry has
no reason to do that.

The lookup asks [Renovate](../../../../renovatebot/renovate) about each marked
pin, held to what `update-policy.yaml` says of it, in one run for each registry,
all at once. The report is Renovate's `report.json`, with each package named by
its purl. A registry that refuses, as one over its limit does, costs its own
pins, each with a warning that says what it answered, and no others. A pin that
is held has the version held back, with `pendingChecks` set and the reason in
`prBodyNotes`. One whose source could not be read never reads as current: the
others are reported, and the outcome is could not run. The lookup judges no
signature: `apply` does.

A pin may be of a Git repository on any host that answers by https, with
[a login](#a-private-git-server) where it wants one. Its purl has the address:

```yaml
T: v1.4.0 # pin: pkg:generic/t?vcs_url=git+https://git.example/o/t
```

An address with a login in it is refused where the marker is read, by its file
and line. `apply` takes a new tag only when that host says it names the commit
the report has.

Renovate reads no date of a new commit of a Git branch, of a new tag outside
GitHub, nor of a new archive there, so `lookup` reads them itself. A branch's
pin moves to the newest commit that is old enough by its commit date, and a tag
is as old as the commit it names. The committer writes that date, so someone who
can push a tag can make it look older than it is. An archive has the date that
the package which reads its host registers, as CodeRabbit's does its
`Last-Modified`. Where nothing dates it, the pin waits, and is reported as held
for want of a release date, unless a rule says that it may move without one. A
rule of `minimumReleaseAge: 0 days` leaves it nothing to wait for. An image
waits for its build date instead, which `apply` reads. The date of a chart's
version is `created` in its server's index, which whoever publishes there
writes: Helm sets it to when the index was made or the chart was added to it. So
it too can say that a version is older than it is.

Each type of purl has a kind of registry. This module looks up npm's, crates.io,
PyPI's and Wolfi's, and servers of Helm charts. A program of your own can add
another's, such as RubyGems', with
[`registry.Register`](../../pkg/pins/registry), in a Go package that it imports.
This module can't be given one yet, so a pin of any other kind is reported as
one that could not be looked up. A registration gives the hosts of the public
registry, what Renovate calls the kind, and how its versions order. A kind with
no public registry, as charts have none, names no host, and each of its pins
says where its package is by `repository_url`. What this document says of npm
packages holds for the others too, but for the token of a private registry. A
version that its registry gives no date for is held, as a new archive is.

A kind may also say what osv.dev calls its packages, such as `PyPI`. The lookup
then asks osv.dev which of its releases fix a known vulnerability, as it does of
npm's, so a pin takes such a fix before its age. Where a registry takes several
names for one package, as PyPI does `jaraco.context` for `jaraco-context`, the
kind can give the form to write. A marker with another is refused and told the
right one, since osv.dev's records go by that.

`apply` confirms a new version only where a package registers what reads it,
with `RegisterVersions`, as the npm module does, and otherwise says that it
can't judge it. `lookup` and `apply` have what a package registers when their
module imports it.

`compare-lookups` compares another lookup's report with this one's. `apply`
judges what each offers, and a Markdown table has every pin that the two come to
different versions of, with why. It lists a pin that only one knows a newer
version of, or that one could not look up, as well. The rules whose day has
passed follow, so someone sees that they can go.

## What a pin may move to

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
their files, `matchFileNames`, each exact or a pattern with `*` and `**`, or by
the kind of registry they are of, `matchDatasources`: `npm`, `crate`, `pypi`,
`apk` or `helm`. Every other character stands for itself, so
`app/[slug]/pins.yaml` is that file. No other option of Renovate's that matches
a name, such as `matchPackageNames`, is one here. Every rule needs a
`description`, which says why it is there.

A rule states a SemVer range or `"*"`, `allowedVersions`; whether pre-releases
count, `ignoreUnstable: false`; the days a release waits,
`minimumReleaseAge: 7 days`; that a release with no known date may move the pin,
`minimumReleaseAgeBehaviour: timestamp-optional`; that no release moves the pin
until someone approves it, `dependencyDashboardApproval: true`; that something
else moves the pin, `enabled: false`; or where its package is read from,
[`registryUrls`](#registries-of-your-own). Any other option is an error. A pin
whose line names a kustomize Transformer follows that alone, but for whether it
waits for approval or something else moves it.

Above the rules, `minimumReleaseAge` states how long a release waits where no
rule says otherwise, as Renovate's option of that name does at the top of its
configuration:

```yaml
minimumReleaseAge: 7 days
```

Without it a release waits 3 days, since a compromised one is usually found and
pulled within days. With `0 days` nothing waits past the end of the day, in UTC,
that it was released on. It holds for every pin and every requirement of a
`go.mod`, and [`go-generate`](../../../../golang/go)'s `update` and the pin
transformers follow it too, so it is the one place to state the age. No module
has a setting for it, and Dagger says nothing of a setting in `dagger.toml` that
its module does not have: an age stated there holds for nothing.

A pattern's `*` is one path element of a purl and `**` any number of them. It
has to write a purl's `vcs_url` as `git+https`, while an exact name may also
escape it, as `git%2Bhttps`. `pkg:generic/**/git.example.com/**` matches each
such pin of a whole server. Capitals count only where the package's registry
tells names apart by them, as npm does: `pkg:golang/github.com/Azure/**` and
`pkg:golang/github.com/azure/**` match the same modules. Otherwise a pattern is
compared with a purl that has nothing escaped and the name as its registry has
it: `pkg:npm/@scope/*`, not `%40scope`, and `pkg:pypi/my-*`, not `my_*`.

A rule whose name no pin has does nothing, and its pins follow another rule or
none. `update-policy` fails and names each such rule, and each name in one that
matches neither a marked pin nor a requirement of a `go.mod`, direct or
indirect. It could not run in a workspace without the file, where every pin
moves to patches only.

A pin that no rule gives a range moves to patches only, those with the major and
minor version it is at. One at no such version stays where it is, as an APK, a
GitHub Action pinned by its commit alone and `latest` do, and so do two pins of
one source at different versions. The lookup's report names each pin its policy
holds and the version it is held from, so a pin that should follow every release
needs a rule with `allowedVersions: "*"`.

A pin that waits for approval is looked up as any other, and `apply` leaves it
where it is, a fix for a vulnerability included. That is for a pin a step of the
workspace's own moves, or one a person should.

A pin that something else moves is one that no lookup here can read, as a tool
on a private Git server, or that a script of the workspace's own moves:

```yaml
- description: The release job on our own server moves these.
  matchDepNames:
  - pkg:generic/*?vcs_url=git+https://git.example.com/**
  enabled: false
```

No registry or repository is asked about such a pin. A lookup's report has it as
skipped, the field `skipped` beside the report says which rule left it out, and
the outcome is clean without it. `apply` leaves it where it is whatever a report
offers, with each version in `held`, and `floors` doesn't raise it. `held-fixes`
still judges it: a vulnerability is there whoever moves the pin. A later rule
with `enabled: true` takes it back. A marked Go module that
[`GOPRIVATE`](#go-modules) names is skipped in the same way, with no rule. It
says nothing of a Git repository, which takes a rule as above.

A rule may hold until a day, which `matchJsonata` states in this one form:

```yaml
- description: Version 2.1 fixes the generator, and is due in May.
  matchDepNames:
  - pkg:github/example/tool
  matchJsonata:
  - "$now() < '2027-06-01'"
  allowedVersions: "< 2.0.0"
```

This one holds to the end of 31 May, in UTC. From 1 June the lookups, `apply`
and `apply-requirements` go by the rules before it. `floors` and `held-fixes`
follow it until someone removes it, since what they write or find must not
change by itself.

A caller finds the rules whose day has passed in the field `passed` of what a
lookup returns, one a line, empty when there is none. They change neither its
outcome nor its report.

## Clients that wait for their server

A client library should not be newer than the server it talks to, since it may
ask for what the server doesn't have. The `clients` setting names Go modules
that are clients, and the server whose pin they stay at or behind:

```toml
[modules.pins.settings]
clients = [
  "pkg:golang/example.com/client/**@0.{{minor}} pkg:github/example/server",
]
```

Each statement is about one server, in words with spaces between:

- **The clients,** each a module or a pattern of them, with the newest version
  it may have. `{{major}}`, `{{minor}}` and `{{patch}}` are the server's, for
  libraries that are numbered apart from it. `0.{{minor}}` allows any patch of
  that minor release, and `0.{{minor}}.{{patch}}` the server's patch at most.
  What says how the server was packaged is left out: at `1.4.0-r0` or
  `v1.4.0-debian-12` it is at 1.4.0. At `v1.4.0-rc.1` it is before 1.4.0.
- **What is no client,** as `!pkg:golang/example.com/client/other`, though a
  client's pattern matches it.
- **The server,** by the purl its pin has, whatever kind it is. It may be a pin
  that says what runs elsewhere and that something else moves.
- **The server's files,** each a path or a pattern, when more than one file pins
  it at different versions.

`server-versions` writes a rule with that range for each `go.mod` that requires
a client, into a region of `update-policy.yaml` that you add once, after the
last rule:

```yaml
# BEGIN pins/server-versions
# END pins/server-versions
```

The range only narrows what the rules before the region allow. When the server's
pin moves, the region is stale until it is written again. A fix for a
vulnerability that only a client ahead of the server has is held, and
`held-fixes` names the rule, with the server and its version.

**A client that no earlier rule names is held to patches,** its fixes too. A pin
with no rule at all takes a fix from any later version, but this region gives
the client a rule. So a fix in a later minor release then waits for you, though
the server's version would allow it, and `held-fixes` names it. To let the
client take each version up to its server's, write a rule for it before the
region:

```yaml
- description: The client may move up to its server's version.
  matchDepNames: ['pkg:golang/example.com/client/**']
  allowedVersions: "*"
```

Its other updates then cross minor releases too.

`update-policy` fails on a client that is ahead of its server already, in any
`go.mod`, also when only another requirement brings it in, or when a `replace`
directive sets its version. It fails too when the rules leave a client no
version at all, and for a name left out that is of no client. A client that is
replaced by a directory or by another module can't be judged, and a note of the
receipt names it. A statement that names no client, no server or a file without
a pin, or a server at two versions, ends it as "could not run", and
`server-versions` fails on it.

`update-policy` doesn't see that the region is out of date, empty or missing.
The generator's own check, `pins/server-versions/stale`, does. A workspace that
runs its checks by name needs both.

## Pins that move together

Some pins are right only together, such as the `k8s.io` modules, or a chart and
its images. `groupName` puts the pins of a rule in a group, and `apply` and
`apply-requirements` then move each of them or none:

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
  is behind the others may catch up. One that something else moves keeps the
  others at its version.
- **At different versions.** The pins stay when one of them has a newer version
  it can't move to: it is too young, unsigned, withdrawn or unreadable, or it
  waits for approval. A pin that is up to date holds nothing back, and neither
  does a version that the policy leaves out, or a pin that something else moves.
  To hold a whole group, write the rule for all of its pins.

A group whose pins are at one version now is of the first kind. Two settings in
`dagger.toml` say otherwise: `oneVersionGroups` names groups that must be at one
version, and `apply` reports one that has come apart, while `anyVersionGroups`
names those that need not be.

A security fix goes first. `floors` raises the one pin that needs it, even where
that takes a group apart, since it reads no source and can't tell which versions
the others have. The next `apply` moves the others to that version, or reports
the group when `oneVersionGroups` names it.

Each held pin names the one that holds it, and why. The pins of markers and the
requirements of `go.mod` files are applied apart, so a group that has both is
judged as two. A family whose modules are released one by one, as the AWS SDK
for Go, is no group: of many modules, one is nearly always too young.

## What apply confirms

`apply` moves pins to the versions a lookup report offers, Renovate's
`report.json` with each package named by its purl, as `pins.json` writes it but
for its version. It finds each pin by its marker, looks the new version up at
its source, and writes the version and what fixes its content together, where
they stand. A version that does not exist, whose tag names another commit or
digest than the report says, or that is not newer is refused. So is an image or
a release's file that the workspace's rule for who may sign it rejects, and a
pin written from a file of the workspace, as the engine's image is from
`dagger.toml`: the refusal names the file to change. An image's tag that names
no one release, such as `latest` or `3.20`, may keep its name and move its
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

In a shell script, whose name ends in `.sh` or `.bash`, a pin is what a variable
or an element of an array is assigned, or the default it has when nothing else
is given:

```sh
VERSION=${VERSION:-1.2.3} # pin: pkg:npm/tool
```

A marker beside anything else, such as an argument of a command, is refused, so
that no pin is passed over.

In HCL, a pin is a string that an attribute is given, also one in a list or an
object:

```hcl
version = "1.2.3" # pin: pkg:npm/tool
```

HCL is read in files whose name ends in `.hcl`, `.tf`, `.tofu` or `.tfvars`. A
string with a variable in it, or one that a function is given, is no pin, and a
marker beside it is refused.

A Dockerfile has no comment at the end of a line, so there the marker stands on
a line of its own, right above the image that a `FROM` or a `COPY --from` names,
or the value of an `ARG` or an `ENV`:

```dockerfile
# pin: pkg:oci/tool?repository_url=ghcr.io/owner/tool
FROM ghcr.io/owner/tool:1.2.3@sha256:<digest>
```

An image is written with its registry, as `docker.io/library/alpine` is. A
marker anywhere else is refused, also in a `RUN`. A Dockerfile is a file named
`Dockerfile` or `Containerfile`, with or without an ending after a dot, or one
whose name ends in `.Dockerfile` or `.dockerfile`.

A unit of systemd is read the same way, and so is a Quadlet, which Podman makes
a service of. The marker stands right above the setting whose whole value is
pinned, or above an `Environment` that gives one variable:

```ini
[Container]
# pin: pkg:oci/tool?repository_url=ghcr.io/owner/tool
Image=ghcr.io/owner/tool:1.2.3@sha256:<digest>
```

An image within a command, as `ExecStart` has one, is no value of its own: give
it to a variable. Read are files whose name ends in `.service`, `.container`,
`.image`, `.build`, `.volume`, `.network`, `.pod` or `.kube`, and each `.conf`
in a directory whose name ends in `.service.d` or `.container.d`.

`dagger check pins/markers` fails when a marker can't be read, since nothing
looks up such a pin. It also finds a marker in a file of any other kind, such as
a script whose name has no ending, and one inside a string, such as the text a
shell script writes to a file or a script in YAML: give the version to a
variable outside the string, with the marker there. Documents, in Markdown or as
plain text, may show a marker as an example, so they are left out. So are a
comment that says something before the marker, the strings of a Go file, and
what `.krmignore` lists. In YAML such a comment is refused, as is every marker
there that stands beside no value.

A file of a GitHub release is downloaded and hashed, so its digest never comes
from the report alone. One whose bytes differ from what the report, GitHub or a
checksum file of the release says is refused. Where its name holds the version,
as `shellcheck-v0.12.0.linux.x86_64.tar.gz` does, the value that holds that name
moves with the pin.

A Python package moves to a release that PyPI lists, has a file of that `pip`
installs, and that its publisher yanked no file of. A package in quarantine
moves nowhere. Releases are ordered as
[PEP 440](https://peps.python.org/pep-0440/) says, so `1.0rc1` is before `1.0`
and `1.9` before `1.10`. A pin at what is no such version, as `latest` or
`2004d`, has no order, and stays.

A Helm chart has no public registry, so each pin of one names its server, by the
address that `helm repo add` takes:

```yaml
version: 1.2.3 # pin: pkg:helm/tool?repository_url=https://charts.example.com
```

It moves to a version that the server's `index.yaml` lists, once the archive
that the index names for it has the digest that the index gives. One with no
digest there, or with another, is refused. The archive may be at another host,
and both are read by `https` with no login, so a chart behind one is not looked
up. A version that the index marks as deprecated counts as withdrawn, and an
older one that it doesn't mark so stays good. A chart in a registry of images is
pinned as an image is, by `pkg:oci`.

A version the report holds back, with `pendingChecks` or among the
`pendingVersions` of another, as one released too recently, moves no pin and is
no fault. `apply` names each such pin in `held`, with the version it waits for
and why, beside its outcome, which stays clean. In a report of `lookup` that
covers a pin its update policy holds, with the range of the policy.

A report may offer a pin several versions, as Renovate does when it keeps
patches, minor and major releases apart. The pin moves to the newest that
`update-policy.yaml` allows and that is not too new. Each newer one is in
`held`, with the rule that keeps the pin from it. A pin no rule gives a range
takes patches alone. A workspace without the file allows every version. A pin
whose Transformer is explicit takes the one version a report offers; with
several, `apply` cannot tell which that Transformer allows, so the pin stays and
the run could not judge it. One whose rule says
`dependencyDashboardApproval: true` stays whatever the report offers, each
version of it in `held` with the rule's description.

Renovate knows when a release was published only where its source says so, which
few image registries do, so `apply` reads the build date a new image states in
its config, linux/amd64's for one of several platforms. That date is the
publisher's own word. An image dated after the cutoff of the pin's
`minimumReleaseAge`, a rule's or the workspace's, waits, and so does one with no
known date, as a reproducible build that writes 1970-01-01. Such a pin is in
`held` too. A tag that names no one release, such as `latest`, moves as
published, since it keeps no older build to wait on. Of any other pin `apply`
takes the report's word: what `lookup` holds for its age stays, and a report
from elsewhere that offers a version without its date moves the pin.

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
of any pin. `details` holds the same, in JSON.

## Go modules

`lookup-requirements` has Renovate look up every module that a `go.mod` requires
directly, each held to what `update-policy.yaml` says of it: a rule names one by
its purl, as `pkg:golang/golang.org/x/mod`. Renovate chooses among the versions
Go lists, which leaves out the ones a module's authors withdrew. The report is
Renovate's `report.json`, by `go.mod`. A new major version is reported and held,
since it is another module by another path. A requirement that a `replace`
directive reads from a directory is listed and not looked up.

`apply-requirements` moves them to the versions that report offers, each judged
as `apply` judges a pin: the newest that `update-policy.yaml` allows, once Go
lists it. [`go-generate`](../../../../golang/go)'s `move-to` then has Go move
them, tidy every module and set its go directive. A module that moves may
require another at a newer version than that one is to be at, as one the policy
holds. Then nothing moves, and `reason` names both. A workspace that uses it
sets `movedElsewhere` for `go-generate`, whose `update` then moves none:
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
to whatever else moves it, `advisories` looks up no vulnerability of it, and
`go-generate` has Go read it from its own host, or from the directory that the
`privateModules` setting names. The checks that download modules take the list
as [a setting of their own](../../../../golang/go/README.md#private-modules).
Dagger's Go SDK, which tidies the Dagger modules, does not read it.

The same option says where the other modules are read, and which checksum
database Go checks them by, in place of the public ones:

```yaml
env:
  GOPROXY: https://go.example.com/mirror
  GOSUMDB: sum.golang.org https://sum.example.com
```

`lookup-requirements`, `apply-requirements`, `advisories` and `go-generate` then
read Go modules there. Each value has
[the meaning that Go gives it](../../../../golang/go/README.md#a-module-proxy-of-your-own),
and the checks take both as settings.

### Registries of your own

npm, Python and Wolfi's packages and crates can be read from another registry
than the public one, such as a mirror in a network that can't reach it. A rule
of `update-policy.yaml` names it, by Renovate's
[`registryUrls`](https://docs.renovatebot.com/configuration-options/#registryurls):

```yaml
packageRules:
- description: npm is read from our mirror
  matchDatasources: [npm]
  registryUrls: ["https://npm.example.com/mirror"]
- description: So is crates.io
  matchDatasources: [crate]
  registryUrls: ["sparse+https://crates.example.com/index/"]
- description: And PyPI
  matchDatasources: [pypi]
  registryUrls: ["https://python.example.com/simple"]
- description: And Wolfi
  matchDatasources: [apk]
  registryUrls: ["https://apk.example.com/os?arch=x86_64"]
```

`lookup`, `apply` and `advisories` then ask that registry, and so do the checks
of [`vuln-validate`](../../../../golang/vuln/README.md) in a workspace with no
`advisories.json`. None asks the public one about those packages, not even when
the one named fails: the pin is then reported as not looked up, and a check
could not run.

- A rule has one datasource and one address, in the form shown, which is
  Renovate's. For Wolfi, every architecture is read below that address, though
  it names one.
- Two distributions may share a format of package, and so a datasource, once a
  Go package registers the second. A rule that names a registry then says whose
  packages it is for, as `matchDepNames: ["pkg:apk/wolfi/**"]`. Any other rule
  with that datasource is for both, unless `matchDepNames` narrows it.
- `matchDepNames` narrows a rule to some npm packages, crates or Python
  packages, as `pkg:npm/@team/**`, and the last rule that matches a package
  counts. Wolfi's packages are in one index, so a rule for them is for all.
  `matchFileNames` and `matchJsonata` are refused beside `registryUrls`.
- A pin whose purl has a `repository_url` of its own is read there, whatever a
  rule says. `registryAliases` is the other way around: it says which registries
  that a pin or a lock names are
  [mirrors of the public one](#mirrors-of-public-registries), and `registryUrls`
  says where the public one's packages are read.
- An address with a user or a password is refused, since the file is committed.
  An npm registry gets the token that the [`npmrc`](#a-private-npm-registry)
  setting has for its address, and no other. There is no setting for a login to
  a registry of crates, Python packages or Wolfi's.
- What fixes a package's content stays. A crate has to be what the registry's
  index says, and Wolfi's keys have to verify the index that `apply` reads.
- An index of Python packages has to answer in the JSON form of the
  [Simple API](https://packaging.python.org/en/latest/specifications/simple-repository-api/),
  as PyPI does. One that answers in HTML alone need not say which release was
  withdrawn, so `apply` moves no pin by it and says why.
- A registry of crates says in its `config.json` where they are downloaded from.
  When that is crates.io, a check that needs a crate's `Cargo.lock` ends as
  could not run. A copy of the index has to have an address of its own there.
- `lookup` reads a crate version's date from the index. When the registry's
  index leaves it out, crates.io isn't asked for it: the version waits, and the
  report says `host-disabled`.
- A redirect is followed to wherever the registry sends it.

osv.dev is still asked for the vulnerabilities themselves. A workspace that
can't reach it has `advisories.json` written where it can be reached.

### A mirror or the engine's proxy

A mirror serves what these modules look up, move and check. The tools that they
run are installed from the public hosts all the same, each held to its own pin
and lock, and no setting here changes where from. A network that can't reach
those hosts needs a proxy for them, which is the engine's to use:

- An engine with
  [`HTTPS_PROXY`](https://docs.dagger.io/reference/configuration/proxy) set
  pulls images and clones repositories through that proxy, and gives the
  variable to every container it runs. When the proxy can't reach a mirror, name
  the mirror's host in `NO_PROXY`.
- A proxy that opens TLS signs with an authority of its own. An engine
  [given its root](https://docs.dagger.io/reference/configuration/custom-ca)
  trusts it, and tries to install it in each container.

Both are Dagger's own, for the engine as a whole. Where the network lets the
proxy reach the public hosts, it is all that is needed. Name a mirror where
packages have to come from one, or where the proxy lets fewer hosts through.

### A private npm registry

A private npm registry wants a token. It is given in an `.npmrc`, as npm reads
it and `npm login` writes it:

```ini
//npm.example.com/:_authToken=...
```

```toml
[modules.pins.settings]
npmrc = "file:///home/reader/.npmrc"
```

A pin of `pkg:npm/%40team/tool?repository_url=https://npm.example.com` is then
looked up in that registry, and `apply` confirms its new version there. The
token of `//registry.npmjs.org/` does the same for the private packages of npm's
own registry, whose pins need no `repository_url`. `lookup`, `apply` and
`advisories` all read this one setting.

- A token goes to the host, the port and the path that its line names, and to
  what is under that path. When the registry redirects to another host, the
  token stays behind. Of two lines that match, the longer path counts, as for
  npm.
- A token is never sent unencrypted. A pin whose registry's address begins with
  `http://` is not looked up when there is a token for it, and the report says
  so. A registry on the machine itself is the exception.
- Without a token for its registry, a pin is not looked up, and the report says
  why. A registry that refuses the token is reported with the status it
  answered, never as one that has nothing newer.
- The token itself must be in the file. A line whose value is a variable, such
  as `${NPM_TOKEN}`, or a login by `_auth` or `_password` is not read, and the
  report says so for a pin of that registry.
- The token is in neither the report nor the log.

Nothing else of the file is read. Its `registry` and `@scope:registry` are
ignored, since they count for whoever has the file, and not for the workspace. A
pin's marker says where the pin is from, and the `.npmrc` beside a
`package-lock.json` says it for what the lock leaves open. The field
`ignoredSettings` beside the report names those settings, and the logins that
are not supported, when the file has them.

osv.dev is asked about every package of npm's own registry, a private one too,
since nothing in a pin tells them apart. It is asked about none of another
registry.

### A registry with a certificate of your own

A registry on a private network may have a certificate that an authority of your
own signed, and not a public one. Its root certificate is given in a folder with
the layout of Docker's
[`certs.d`](https://docs.docker.com/engine/security/certificates/), one for each
host, with its port if it has one:

```text
certs.d/registry.example.com:5000/ca.crt
certs.d/tokens.example.com/ca.crt
```

```toml
[modules.pins.settings]
registryCertificates = "./certs.d"
```

`lookup`, `apply` and `advisories` then trust each root for the host that its
folder names, beside the public ones, and `apply` checks signatures there with
it. It counts for registries of images and of packages, and for a host that an
archive is downloaded from.

- A root counts for one host and one port, and no name is a pattern. A host with
  no port is the same as with port 443, and a folder for each of the two is
  refused.
- A registry may have another host issue its tokens. That host needs a folder of
  its own, and the reason names it when it has none. `apply` and the signature
  check ask it only when the registry gives its name, and refuse a private IP
  address in its place.
- A pin whose registry has a certificate that is refused is reported as one that
  could not be looked up, with what is wrong: its authority is not trusted, it
  has expired, or it is for another name. The other registries are still judged.
- The field `unusedCertificates` beside the report names each folder whose host
  the lookup had no use for. It may be misspelled, or a host that only `apply`
  is led to.
- A registry should send its certificate with the intermediate that signed it.
  When one doesn't, its root alone is refused: put both the root and the
  intermediate in its folder.
- Nothing turns the check of certificates off.
- [`vuln-validate`](../../../../golang/vuln/README.md#what-the-checks-judge-by)
  has no such setting, so where it would read such a registry itself, have it
  read the `advisories.json` that `advisories` writes.

[Renovate](../../../../renovatebot/renovate), which does the lookup, trusts a
registry's root for the hosts that the registry redirects to as well. Only a
registry that is named can cause that, the root is one that is trusted already,
and no login goes along. `apply` and the signature check hold each root to its
own host, so no pin moves on the word of such a host alone.

A folder with no certificate, or with anything but certificates whose names end
in `.crt`, is refused. A client's certificate, as `client.cert` and `client.key`
beside the root, is not supported. Git servers are not either: git asks them,
and reads none of these.

### A private Git server

A private Git server wants a login. It is given as git's credential store writes
it, a line for each server:

```text
https://reader:TOKEN@git.example.com
```

```toml
[modules.pins.settings]
gitCredentials = "file:///home/reader/.git-credentials"
```

A pin of `pkg:generic/tool?vcs_url=git+https://git.example.com/team/tool` is
then looked up there, and `apply` reads its new commit there.

- A login goes to the host and the port that its line names, by https alone.
  Characters that a URL gives a meaning, such as `@` and `/`, are written
  percent-encoded, as git writes them.
- Each repository is first asked without the login. One that anybody can read
  never gets it.
- A repository that redirects to another server is refused, and the report names
  that server. Its address is then to be written in the pin.
- A login that the server refuses is reported as refused, and so is a repository
  that refuses to be read without one when none was given for it.
- The password is in neither the report nor the log.

A line with a path, as `credential.useHttpPath` has git write, is refused: git
reads it as the login of one repository or of the whole server, depending on
that setting. Two logins for one server are refused too. SSH keys and credential
helpers are not read, nor is a login within a pin's own address.

### Mirrors of public registries

A pin's purl can name another registry than the public one, by its
`repository_url`, and a `package-lock.json` can lock a package from one. A
public package can have the same name, so no public registry or database is
asked about such a package. `lookup` reports the pin as not looked up,
`held-fixes` counts it as of another registry among the pins that no source of
advisories reads, and
[`vuln-validate/npm`](../../../../golang/vuln/README.md#npm) doesn't judge the
locked package. When that registry is a mirror of the public one, say so in
`update-policy.yaml`:

```yaml
registryAliases:
  npm.example.com/npm-remote: registry.npmjs.org
  npm.example.com/crates-remote: index.crates.io
```

A pin of `pkg:npm/prettier?repository_url=https://npm.example.com/npm-remote` is
then looked up as `pkg:npm/prettier`: its versions, its age and its advisories
are the public package's. `apply` writes its new version and leaves its marker
as written. A package locked from the mirror is judged as npm's own.

A rule's `matchDepNames` matches such a pin by both purls: the one that its
marker writes, with the `repository_url`, and the public one. So a rule that
names the mirror still holds once the mirror is stated here, and a rule for the
public package then holds for the pin too.

The key is a host, or a path under one, which one server needs that holds a
mirror and a private registry. It matches whole path elements, and everything
below it counts as the mirror: the names of a private registry's packages there
are asked of the public one, so name only the mirror's own path. The value is
the host of the registry mirrored, and it counts for that kind of package alone:

| Packages | Value                                                   |
| -------- | ------------------------------------------------------- |
| npm      | `registry.npmjs.org`                                    |
| crates   | `crates.io`, or `index.crates.io` or `static.crates.io` |
| Python   | `pypi.org`, or `files.pythonhosted.org`                 |
| Wolfi    | `packages.wolfi.dev`                                    |

A mirror of any other registry is an error, since nothing here would read it:

- An image's purl always names its registry, which is the one asked.
- A Go module's path says where it is from, and `GOPRIVATE` names the private
  ones.
- A `pkg:github` pin of another server is of that server's repository.

A pin whose purl has a `download_url` elsewhere is still not looked up, since
that names one file. The mirror changes only what a pin is looked up as, and not
where a tool module installs it from. The option and its meaning are
[Renovate's](https://docs.renovatebot.com/configuration-options/#registryaliases),
for a cache of a public registry, but Renovate itself doesn't follow it for
these packages.

## Known vulnerabilities

`advisories` writes `advisories.json` at the workspace's root, one section for
each source of advisories an ecosystem registers with the
[advisories package](../../pkg/advisories): the advisories of every package the
workspace pins in that ecosystem, from its database, with the database's
revision, and what applying them offline needs. The Go modules' source reads
osv.dev, each advisory once, as the Go vulnerability database's record when it
has one, each fix resolved to a tagged release, with the requirements of that
release. It covers the modules that such a release would bring in as well, so a
raise that adds a requirement needs no second run, and one that would add a
version that a record names is held. Wolfi's reads its security database and
osv.dev and keeps what either lists, since each has fixes that the other lacks:
when one can't be read, no file is written. A fix above a pin that Wolfi's index
no longer has is the next version it has. When there is none, the pin stays and
`held-fixes` names which of the two lists the fix. Those of npm packages, crates
and Python packages read osv.dev too. In place of a fix that its publisher
withdrew they name the next release, which for an npm package or a crate is one
of the same major version. A Python package is raised to no pre-release.

A fix that is no release to move to, since it was withdrawn or never tagged,
still ends the versions that the advisory affects. The file has that end beside
the release to move to, as `ends`, so a pin past the fix is not raised. A Go
module withdraws a release with a `retract` line in the `go.mod` of its newest
one.

An npm tool or a crate runs what its lock locks, so the file covers that as
well: every package that a `package-lock.json` of the workspace locks from npm's
own registry or [a mirror of it](#mirrors-of-public-registries), and every crate
that the `Cargo.lock` published in a pinned crate locks. The section of the
crates also lists what each pinned one locks, read from crates.io, or `null` for
one that publishes no `Cargo.lock`. `floors` raises none of these. A change that
locks another package leaves the file without it until `advisories` runs again.

The file also names every package it was asked about, so one with no known
vulnerability differs from one that nobody looked up. A reviewer sees which
advisories arrived as a diff of that file. `floors` reads only the file, so
every reconcile runs it and its stale check holds the workspace to it: each
source raises each pin in its files out of every range that affects it, a Go
requirement to the smallest release that fixes it, with what that release needs,
an npm package, a crate or a Python package to the smallest version that nothing
known affects, and a Wolfi pin to the highest version that fixes an advisory
against it. Nothing moves down, replaced requirements and the Dagger SDK are
held, and on a tree already above every floor it changes nothing. It owns no
value it moves: each is a floor on a requirement `go-generate/update` owns or a
pin that the lookups move, which the reconcile holds to rises, in the order each
value's kind registers. Neither generator names an ecosystem: each reads the
registered sources. The nightly run writes the file from the network and applies
it; when a fix listed since raises a pin, it starts the upgrade, which commits
both, so a fix arrives the night its database lists it, as do the floors of a
module no go.mod required when the file was last written.

A rule of `update-policy.yaml` holds a floor too: a pin stays when the rule's
range leaves the fix out, the pin waits for approval or something else moves it,
and so does one whose fix would move another past its rule. It still takes the
part of the fix that the rules allow. Any range but `"*"` holds every fix of a
Wolfi pin, since a range cannot be read for an APK's version. With no rule, a
pin takes its fix, across a major version too, but a release doesn't take a
pre-release: that needs a rule with `ignoreUnstable: false`, or a range that
names one.

`held-fixes` fails and names each fix held that way: the pin, its
vulnerabilities, the version that fixes them and the rule. A pin of a package
that `advisories.json` was not asked about, as one a change just added, ends it
as "could not run", as does a workspace without the file: write the file again
with `dagger generate pins/advisories`.

What it writes follows the databases and names the day it asked them, so it
changes with no change to the workspace. A plain `dagger check` runs the stale
check that Dagger gives each generator, and this one's fails from the next day
on. Leave it out, in `dagger.toml`, and let `advisories-age` say when the file
is too old:

```toml
[modules.pins]
check.skip = ["advisories/stale"]
```

Not every vulnerability has a fix. When no version is free of all that is known
of a package, its pin moves to the one that the fewest affect, and the check
passes with a note that names those left, and the version, if any, that fixes
one but has another. A record may also name a single version and no range, as
one of a malicious release does. The check fails on a pin of that version, and
the pin stays: nothing says which version to take, so choose one. Nor does a pin
move to such a version, whatever else that fixes: the fix is held, with the
record as the reason.

A pin with a checksum stays too, as `1.0.0@sha256:…`, since the checksum is of
the version it has: the check fails until both are written. A range or a tag,
such as `^1.0.0`, `1.0` or `latest`, can't be compared with an advisory, though
`1.0` is a version of a Python package. An npm package, a crate or a Python
package pinned to one ends `held-fixes` as "could not run", and `floors` fails,
both naming the file and the line.

Go modules, Wolfi packages, npm packages, crates and Python packages have a
source of advisories, and a Go package can register another's, as the npm module
does, with [`advisories.Register`](../../pkg/advisories). Where osv.dev knows
the ecosystem, [`marked.OSV`](../../pkg/advisories/marked) is most of it. One
whose versions are not semantic ones, such as PyPI's, gives their order there,
and `held-fixes` and `floors` go by it. A version that the order can't read is
an error, never one that nothing affects. Of those that a record lists one by
one, some are older than the way their ecosystem writes versions: such a one is
compared by its text alone, and a note of the receipt names it. The same note
names a vulnerability whose record has no version at all, as one that gives Git
commits alone: no pin is judged by it.

All but a Go module's are read in every YAML and Go file. A marked pin of
another kind, such as an image or a tool on GitHub, isn't judged, nor is one in
TOML, HCL, a shell script, a Dockerfile or a unit of systemd. The check passes
beside such pins, and a note of its receipt says how many there are of each
kind. A workspace that has no others ends as "could not run". Another note says
which day `advisories.json` was written. The check reads no network, but new
advisories can make it fail on a change that has nothing to do with them. A
workspace can skip it where changes land, in `dagger.toml`:

```toml
[modules.pins]
check.skip = ["held-fixes"]
```

and call it on a schedule, where it exits with a failure as the check does:

```console
dagger call pins held-fixes
```

`held-fixes` doesn't fail on an old file, and nor do the checks of
[`vuln-validate`](../../../../golang/vuln#what-the-checks-judge-by) that judge
by it: a commit then has one verdict on any day. `advisories-age` is the check
that goes by the day. It fails when the committed file was written more than 14
days ago, which means that two weekly upgrades in a row did not land. It reads
only the file, so it is for a scheduled run, before anything there writes the
file again.

Those checks take the file at its word, and a forge folds it away as generated.
`advisories-edited` finds an edit of it. It asks each source again about every
package that the workspace pins and locks, and fails when the file says what no
source did: a record is missing or is no record, a range ends elsewhere, or a
fix that was out is said not to be. What changed after the file was written is
no edit, and a note of the receipt names each instead, for as long as the file
is at most 14 days old: its day is its own word. osv.dev dates its records, and
the registries their releases. Wolfi's security database dates no fix, so one
that it alone lists is in a note too, even when somebody took it out.

The check reads the network, so a change is judged by it only when it touches
the file, a pin, a lock or `update-policy.yaml`. When a source doesn't answer it
ends as "could not run". A file that an older release of `advisories` wrote can
differ in its form, and fails: write it again. A registry or module proxy that
`update-policy.yaml` has read in place of a public one is asked instead of it,
and a note of the receipt names each, for a reviewer to judge.
