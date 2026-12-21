# golangci/golangci-lint

<!-- BEGIN modules -->

| Module                   | Path                                     | What it is                                                                                                                                                                             |
| :----------------------- | :--------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `golangci-lint`          | [`cmd/golangci-lint`](cmd/golangci-lint) | A Dagger module for golangci-lint, from the Wolfi package pinned in env.yaml, rebuilt with the workspace's linters and Go toolchain, with a cache volume and one method per subcommand |
| `golangci-lint-validate` | [`cmd/validate`](cmd/validate)           | A Dagger module that runs golangci-lint in every Go module of the workspace, with the workspace's configuration                                                                        |

<!-- END modules -->

`golangci-lint fmt` runs the formatters the configuration enables, without a
lint run.

The workspace's configuration, [`.golangci.yml`](../../../.golangci.yml),
reports every finding: there is no per-linter or same-issue cap, and every
finding on a line is shown, not just the first. Pointed at another repository,
the check uses that repository's configuration:

```bash
dagger check -W github.com/example/project -m ./modules/golangci/golangci-lint/cmd/validate
```

## The workspace's linters

Each package directory of
[`cmd/golangci-lint/linters`](cmd/golangci-lint/linters), one Go module whose
`internal` packages the linters share, is a golangci-lint module plugin, found
there and built in, and enabled by name in the workspace configuration, so
another repository's configuration runs without them:

- `daggerdoc`: a Dagger check or generator opens its doc comment with a one-line
  summary, the line Dagger shows. The file that declares a module's main object
  opens with its package doc, which Dagger shows as the module's description,
  and the license header follows the package clause.
- `daggerkind`: a Dagger module keeps the contract of its role, read from what
  it declares, as [the modules README](../../README.md#contracts) gives them,
  and a check or generator of any module reads the workspace only through the
  `declaration.Files` it declares. A generator's first statement defers
  `hold.Changes` with those Files, so it refuses a change outside them however
  it runs.
- `layout`: library code names neither a top-level directory of the repository's
  own layout, which the repository lists, nor the repository: a string literal
  whose first path element is one of those directories is reported, and so is
  one holding the repository's name as a word, given its path, but for its own
  import paths. Struct tags are left alone. The repository's configuration says
  which files are library code.
- `naming`: a package name is whole words, with the import path carrying the
  domain, as `encoding/json` does; a name that runs words together is reported
  with the split it suggests. A package's words come from its own comments and
  identifiers, and a repository adds terms of its own, each with a reason that
  starts `upstream:`, `initialism:`, `convention:` or `domain:`. It also reports
  names that say nothing (`util`, `common`, `misc`), and any path element or
  identifier over 80 characters.

## Running it

<!-- BEGIN running -->

| Command                                                                                      | What it does                                                           |
| :------------------------------------------------------------------------------------------- | :--------------------------------------------------------------------- |
| [`dagger call golangci-lint --help`](cmd/golangci-lint)                                      | lists the functions of `golangci-lint`                                 |
| [`dagger call golangci-lint-validate --help`](cmd/validate)                                  | lists the functions of `golangci-lint-validate`                        |
| [`dagger check golangci-lint-validate/configured`](cmd/validate/configured.go#L62)           | fails when a linter that needs settings is on without them             |
| [`dagger check golangci-lint-validate/modules/lint`](cmd/validate/main.go#L83)               | fails when golangci-lint reports anything in the module, or cannot run |
| [`dagger generate --generator=golangci-lint/bindings -y`](cmd/golangci-lint/bindings.go#L32) | regenerates commands.gen.go from the pinned golangci-lint              |
| `dagger generate --generator=golangci-lint/wolfi-lock -y`                                    | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins,    |

| Pin                                                | Pinned by               | Verified by                                    | Value       |
| :------------------------------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `https://packages.wolfi.dev/os?name=golangci-lint` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `2.16.0-r0` |

<!-- END running -->
