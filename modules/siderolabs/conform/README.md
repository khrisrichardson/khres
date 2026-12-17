# siderolabs/conform

<!-- BEGIN modules -->

| Module             | Path                           | What it is                                                                                                                                                                    |
| :----------------- | :----------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `conform`          | [`cmd/conform`](cmd/conform)   | A Dagger module for conform, the policy enforcer for commits and pull requests, built from source at the commit of the tag pinned in env.yaml, with one method per subcommand |
| `conform-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's commits with conform                                                                                                              |

<!-- END modules -->

[`dagger-generate`](../../dagger/dagger) wrote the `conform` module. conform has
no release without a pre-release, so the tag is given:

```bash
dagger call dagger-generate toolchain --repo=github.com/siderolabs/conform \
	--pkg=cmd/conform --tag=v0.1.0-alpha.33 -y
```

The module builds `conform` with the workspace's Go toolchain and runs it in the
pinned Wolfi image.

## conform-validate

The `conform-validate/commits` check runs `conform enforce`, as Talos's
`make conformance` does, on the commit at HEAD, against the workspace's
[`.conform.yaml`](../../../.conform.yaml). The policy follows Talos's own:
conventional commits with an imperative, lower-case header of at most 89
characters, a required body, a DCO sign-off and US spelling. Talos also requires
a signature by a member of the `siderolabs` GitHub organization and an MPL-2.0
header on Go files, which do not apply here.

conform checks HEAD's message as its author wrote it. A squash merge on GitHub
appends the pull request's number to the header, as in `(#31)`; the check
removes that suffix before conform reads the message, so a header that met the
limits in its pull request meets them on `main` too.

A workspace without a `.conform.yaml` fails the check, rather than passing with
nothing checked: a repository with no policy leaves the check out. conform reads
the history from the `.git` Dagger gives for the workspace's HEAD, which a
linked worktree has as well as a checkout; a workspace without a HEAD commit has
no history to read, and fails.

## Running it

<!-- BEGIN running -->

| Command                                                                          | What it does                                                       |
| :------------------------------------------------------------------------------- | :----------------------------------------------------------------- |
| [`dagger call conform --help`](cmd/conform)                                      | lists the functions of `conform`                                   |
| [`dagger call conform-validate --help`](cmd/validate)                            | lists the functions of `conform-validate`                          |
| [`dagger check conform-validate/commits`](cmd/validate/main.go#L54)              | fails when the commit at HEAD breaks the workspace's .conform.yaml |
| [`dagger generate --generator=conform/bindings -y`](cmd/conform/bindings.go#L39) | regenerates commands.gen.go from the pinned conform                |

| Pin                                         | Pinned by            | Verified by                                   | Value                                                           |
| :------------------------------------------ | :------------------- | :-------------------------------------------- | :-------------------------------------------------------------- |
| `https://github.com/siderolabs/conform.git` | `git/git`, by commit | the commit it names, which a build checks out | `v0.1.0-alpha.33@sha1:18598907d4315be915a0c446fdd8aa9b47ba2c22` |

<!-- END running -->
