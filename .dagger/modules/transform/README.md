# transform

The workspace's own module: the generators that span every project, each
returning one changeset over the whole workspace. Every other module lives under
the project it wraps, in [`toolchains`](../../../toolchains).

<!-- BEGIN generators -->

<details><summary>6 generators</summary>

| Generator                           | What it does                                                             |
| :---------------------------------- | :----------------------------------------------------------------------- |
| [`transform/checks`](checks.go#L36) | writes .github/checks.json                                               |
| [`transform/crds`](main.go#L201)    | regenerates every CustomResourceDefinition from its Go types             |
| [`transform/docs`](docs.go#L92)     | writes the READMEs' reference tables from the code and the accepted list |
| [`transform/format`](main.go#L108)  | runs every formatter: Go, TOML, shell, YAML and Markdown                 |
| [`transform/pins`](main.go#L74)     | brings every pinned version in the workspace up to date                  |
| [`transform/update`](main.go#L171)  | moves every Go module and dagger.lock to their newest dependencies       |

</details>

<!-- END generators -->

`transform/pins` runs every pin transformer the
[kustomize module](../../../toolchains/kubernetes-sigs/kustomize) finds, each on
the previous one's output, after those its module depends on, so one changeset
holds every moved pin.

`transform/pins` and `transform/update` read the network, so their output
changes over time without any change to the repository. They are the two
generators without a stale check.

`transform/pins` reads `GITHUB_TOKEN` from the environment, as the module's
settings in [`dagger.toml`](../../../dagger.toml) name it, for the `cli/cli`
transformer, which nothing else reads it for.

`transform/format` runs gofumpt, then `golangci-lint fmt`, on every hand-written
Go file, taplo on every hand-written TOML file, `shfmt -w` on every shell script
and Prettier on Markdown, and its stale check fails when a committed file is not
as the tool writes it. taplo also covers `dagger.toml`, which Dagger rewrites
when it registers a module, so run the generator after one does. Files that
`.gitattributes` marks generated are left alone, including each module's
`dagger-module.toml`, which the SDK generator writes in its own layout and whose
stale check covers it.

`transform/update` runs `go fix` and upgrades the Go modules as
[decision 9](../../../docs/decisions/0009-upgrades-move-only-the-edges-chosen.md)
says.

`transform/crds` runs `go generate`, with the pinned controller-gen on the
`PATH`, in each package that has a `//go:generate controller-gen` directive.

`transform/docs` writes each project README's tables of its modules and of the
commands that run them, between `BEGIN` and `END` markers, adding both pairs to
a README that lacks them, and draws the dependency graph of
`toolchains/README.md` from the clients `dagger.toml` records. It writes only
into READMEs that exist, so `dagger-validate/project-readmes` fails on a project
with none.

## Running the generators in order

Dagger runs generators in parallel against the same workspace, so one generator
never sees another's changes from the same run. When one change feeds another,
run them one at a time, each after the generators whose files it reads:

```bash
dagger generate --generator=transform/update -y           # Go modules, from their newest versions
dagger generate --generator=dagger-generate/toolchains -y # toolchain modules, from their templates
dagger generate --generator=dagger-generate/config -y     # dagger.toml, from the modules and their imports
dagger generate --generator=go-sdk/generate -y            # the SDK's code and include lists, from dagger.toml and the modules
dagger generate --generator=transform/pins -y             # the pins, from their sources
dagger generate --generator=$TOOLCHAIN/bindings -y        # a CLI's subcommands, from its pinned version
dagger generate --generator=$MODULE/lock -y               # an npm module's package.json and lock file, from its pins
dagger generate --generator=go-sdk/generate -y            # again, for the code the bindings wrote
dagger generate --generator=transform/crds -y             # the CRDs, from their Go types
dagger generate --generator=transform/checks -y           # .github/checks.json, from the modules' checks
dagger generate --generator=dagger-generate/engine -y     # the Dagger CLI and engine pins, from dagger.toml
dagger generate --generator=transform/docs -y             # the READMEs' tables, from all of the above
dagger generate --generator=transform/format -y           # last, the format of what they wrote
```

Each needs running only when what it reads has changed. The generators of a
project, such as `talos-transform/kubernetes`, which reads the pins, run after
the generators whose files they read and before `transform/docs`.

The Go SDK's generated files also record each function's doc comment and source
line. Any edit to a module's Go code therefore needs
`dagger generate --generator=go-sdk/generate -y` afterwards, or
`go-sdk/generate/stale` fails.
