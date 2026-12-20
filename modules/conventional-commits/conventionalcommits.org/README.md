# conventional-commits/conventionalcommits.org

<!-- BEGIN modules -->

| Module                             | Path                           | What it is                                                                                                                                                 |
| :--------------------------------- | :----------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `conventionalcommits-org-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the repository's commits with the grammar releases read them by, and that a release announces each break of a Dagger interface |
| `release`                          | [`cmd/release`](cmd/release)   | A Dagger module that plans the workspace's next release from its history: whether one is due, its version and its notes                                    |

<!-- END modules -->

[`pkg/release`](pkg/release) holds the commit grammar: a
[Conventional Commits](https://www.conventionalcommits.org) header, and git
trailers of the keys it knows. From the commits since the last release it
decides whether another is due, its semantic version, and its notes. It reads no
repository: its caller gives it the commits.

`conventionalcommits-org-validate/commits` holds HEAD to that grammar. Its
header must parse as a release reads it, without the `(#N)` suffix a squash
merge appends, and be of a type the package knows. Its trailers are read with
`git interpret-trailers --parse`, as git reads them, and each must have a known
key: `Signed-off-by` and `Co-Authored-By` naming a person as `Name <address>`, a
closing keyword such as `Closes` naming an issue as an `issue:` reference,
`Decision-Reason`, or `Link` naming an issue of this repository, such as
`issue:#276`. A line shaped like one of those trailers outside the last
paragraph, where git does not read it, fails. A commit that changes a decision
record's decision carries a `Decision-Reason:` and at least one `Link: issue:`
trailer. A record is any Markdown file, whatever its name or place, whose
sections are those of an established template: adr-tools' Context and Decision,
of Michael Nygard's form, whose decision is its Decision section; or MADR's
Considered Options and Decision Outcome, whose decision is its Decision Outcome
section. conform keeps the style rules; `.conform.yaml` lists the release
package's types, since conform needs them to apply its rules to the description,
and the check holds the two lists equal.

A pull request lands as one squashed commit, which keeps the title and message
of its commit when it holds one, and the pull request's own title when it holds
more. The check reads a pull request at the merge GitHub makes of it, and fails
one whose merge brings more than one commit, so the message that lands is the
one it read; a push to `main`, with no merge, has nothing to count.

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

| Package                      | What it does                                                                                                                                                               | Plain Go |
| :--------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/release`](pkg/release) | Holds the commit grammar: a Conventional Commits header, and trailers of the keys it knows, which conventionalcommits-org-validate holds every commit of this workspace to | yes      |

<details><summary>pkg/release</summary>

Package release holds the commit grammar: a Conventional Commits header, and
trailers of the keys it knows, which conventionalcommits-org-validate holds
every commit of this workspace to. It decides from the commits since the last
release whether another is due, its semantic version, and its notes. It reads no
repository: its caller gives it the commits.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                             | What it does                                                        |
| :-------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------ |
| [`dagger call conventionalcommits-org-validate --help`](cmd/validate)                               | lists the functions of `conventionalcommits-org-validate`           |
| [`dagger call release --help`](cmd/release)                                                         | lists the functions of `release`                                    |
| [`dagger check conventionalcommits-org-validate/commits`](cmd/validate/main.go#L114)                | fails when HEAD's message breaks the grammar releases read it by    |
| [`dagger check conventionalcommits-org-validate/dagger-interfaces`](cmd/validate/interfaces.go#L68) | fails when HEAD breaks a Dagger interface unmarked                  |
| `dagger generate --generator=conventionalcommits-org-validate/wolfi-lock -y`                        | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins, |

| Pin                                      | Pinned by               | Verified by                                    | Value       |
| :--------------------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `https://packages.wolfi.dev/os?name=git` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `2.56.1-r4` |

<!-- END running -->
