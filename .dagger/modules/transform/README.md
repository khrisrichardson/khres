# transform

The workspace's own module: the generators that span every project, each
returning one diff over the whole Dagger workspace. Every other module lives
under the project it wraps, in [`toolchains`](../../../toolchains).

<!-- BEGIN generators -->

<details><summary>9 generators</summary>

| Generator                               | What it does                                                             |
| :-------------------------------------- | :----------------------------------------------------------------------- |
| [`transform/crds`](main.go#L386)        | regenerates every CustomResourceDefinition from its Go types             |
| [`transform/docs`](docs.go#L130)        | writes the READMEs' reference tables from the code and the accepted list |
| [`transform/fix`](main.go#L451)         | runs go fix in every Go module                                           |
| [`transform/format`](main.go#L244)      | runs every formatter: Go, TOML, shell, YAML and Markdown                 |
| [`transform/pins`](main.go#L98)         | brings every pinned version in the workspace up to date                  |
| [`transform/replaces`](replaces.go#L35) | writes each go.mod's replaces of the workspace's own modules             |
| [`transform/tidy`](main.go#L413)        | runs go mod tidy in every Go module that is not a Dagger module          |
| [`transform/triggers`](triggers.go#L54) | writes the pull_request paths of each workflow that filters on them      |
| [`transform/update`](main.go#L324)      | moves every Go module and dagger.lock to their newest dependencies       |

</details>

<!-- END generators -->

`transform/pins` runs every pin transformer the
[kustomize module](../../../toolchains/kubernetes-sigs/kustomize) finds, each on
the previous one's output, after those its module depends on, so one diff holds
every moved pin.

A pin moved to an image or GitHub release asset that its signature rule rejects,
such as a release published unsigned, stays where it was. `transform/pins` asks
[`cosign-validate`](../../../toolchains/sigstore/cosign)'s `unverified`, the
signature check's own verification, about each pin it moved, writes each
rejected one back, with the setters of its digest and asset name. The next run
asks again, so the pin moves once its release passes.

A pin moves only to a release published at least three days before the day
`transform/pins` runs: a compromised release is usually found and pulled within
days, so the floor keeps one out of the weekly upgrade. Each pin transformer
gets the cutoff and moves its pin to the newest release published by then, as
the [kustomize module](../../../toolchains/kubernetes-sigs/kustomize) describes.

`transform/pins` and `transform/update` read the network, so their output
changes over time without any change to the repository. They are the two
generators without a stale check, and a reconcile runs them only with
`--network`, as [`upgrade.yaml`](../../../.github/workflows/upgrade.yaml) does
each week, keeping one pull request of what moved.

`transform/pins` prints a `pin` record in JSON for each pin it moves or holds:
its source, the release it was at and the one it moved to, and why. The reason
is the one its transformer reports: the newest release, the newest past the
floor, a release that fixes a known vulnerability, or a release another pin
names. A pin that stays is held: by its signature rule, which writes it back, or
by the floor, when the only newer releases are too new.
`transform/upgrade-notes` reads the records from a reconcile's log and writes a
Markdown table for each reason, which `upgrade.yaml` puts in its pull request.

`transform/pins` reads `GITHUB_TOKEN` from the environment, as the module's
settings in [`dagger.toml`](../../../dagger.toml) name it, for the transformers
that call GitHub: `cli/cli` for its releases, and `git/git` to authenticate to
github.com remotes.

`transform/format` runs gofumpt, then `golangci-lint fmt`, on every hand-written
Go file, taplo on every hand-written TOML file, `shfmt -w` on every shell
script, kyaml on every YAML file, and, on Markdown, shfmt on its shell blocks
and kyaml on its YAML blocks, then Prettier, and its stale check fails when a
committed file is not as the tool writes it. taplo also covers `dagger.toml`,
which Dagger rewrites when it registers a module, so run the generator after one
does. Files that `.gitattributes` marks generated are left alone, including each
module's `dagger-module.toml`, which the SDK generator writes in its own layout
and whose stale check covers it.

`transform/update` upgrades the Go modules as the decision
[upgrades move only the edges chosen](../../../docs/decisions/0007-upgrades-move-only-the-edges-chosen.md)
says. `transform/fix` runs `go fix` in every Go module, Dagger modules included,
so a change to Go code, or a go directive an upgrade moves, gets its rewrites in
the same reconcile.

`transform/crds` runs `go generate`, with the pinned controller-gen on the
`PATH`, in each package that has a `//go:generate controller-gen` directive.

`transform/docs` writes each project README's tables of its modules, of the Go
packages of its `pkg` directory, and of the commands that run them, between
`BEGIN` and `END` markers, adding each pair to a README that lacks it, and draws
the dependency graph of `toolchains/README.md` from the clients `dagger.toml`
records. It writes only into READMEs that exist, so
`dagger-validate/project-readmes` fails on a project with none.

## Reconciling

`transform reconcile` brings every generated file up to date with the checkout's
uncommitted changes:

```bash
# what the changes reach
dagger call transform reconcile -y
# every generator
dagger call transform reconcile --all -y
# and those that read the network, such as the pins
dagger call transform reconcile --network -y
```

The changes wake each generator that reads what they changed, or whose code they
changed, and what each writes wakes the next, until none changes anything. Each
declares what it reads and writes, and a run that writes beyond its declaration
fails. A generator that writes a file another reads, or is built from, runs
first, so an edit to a module's Go code runs `go-sdk/generate` before the
module's own generators, and `transform/docs`, which reads what the others
write, runs after them. A new generator, in a new module or an existing one, is
found and run in the same reconcile. The decision
[a change runs what it reaches](../../../docs/decisions/0009-a-change-runs-what-it-reaches.md)
says why.

CI asks the same of a pull request, from the commit it is based on, and of a
push to main, from main's last commit that passed:

```bash
base=$(git merge-base origin/main HEAD)
# the checks the change reaches, by module
dagger call transform plan --base="$base"
# fails when a generated file is out of date
dagger call transform reconciled --base="$base"
# every generator, ties broken the other way
dagger call transform reconciled --all --reverse
```
