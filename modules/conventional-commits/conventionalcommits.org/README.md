# conventional-commits/conventionalcommits.org

<!-- BEGIN modules -->

| Module                             | Path                           | What it is                                                                                                              |
| :--------------------------------- | :----------------------------- | :---------------------------------------------------------------------------------------------------------------------- |
| `conventionalcommits-org-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the repository's commits with the grammar releases read them by                             |
| `release`                          | [`cmd/release`](cmd/release)   | A Dagger module that plans the workspace's next release from its history: whether one is due, its version and its notes |

<!-- END modules -->

[`pkg/release`](pkg/release) reads commits written as the decision
[Conventional Commits](https://www.conventionalcommits.org), as
`conform-validate/commits` holds every commit here to, and decides from those
since the last release whether another is due, its semantic version, and its
notes. It reads no repository: its caller gives it the commits.

The `release` module, [`cmd/release`](cmd/release), gives it the workspace's
history through Dagger's Git API, and `release.yaml` cuts the release it plans
each week, as the decision
[releases are cut weekly, from the commits](../../../docs/decisions/0012-releases-are-cut-weekly-from-the-commits.md)
says.

```bash
dagger call release plan # the release HEAD makes, if one is due
cd modules/conventional-commits/conventionalcommits.org/pkg && go test ./...
```

## Library

<!-- BEGIN library -->

| Package                      | What it does                                                                                                                                                                                                          | Plain Go |
| :--------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/release`](pkg/release) | Reads commits written as Conventional Commits, as conform-validate holds every commit of this workspace to, and decides from those since the last release whether another is due, its semantic version, and its notes | yes      |

<details><summary>pkg/release</summary>

Package release reads commits written as Conventional Commits, as
conform-validate holds every commit of this workspace to, and decides from those
since the last release whether another is due, its semantic version, and its
notes. It reads no repository: its caller gives it the commits.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                             | What it does                                              |
| :---------------------------------------------------------------------------------- | :-------------------------------------------------------- |
| [`dagger call conventionalcommits-org-validate --help`](cmd/validate)               | lists the functions of `conventionalcommits-org-validate` |
| [`dagger call release --help`](cmd/release)                                         | lists the functions of `release`                          |
| [`dagger check conventionalcommits-org-validate/commits`](cmd/validate/main.go#L50) | fails when HEAD's header is not one a release counts      |

<!-- END running -->
