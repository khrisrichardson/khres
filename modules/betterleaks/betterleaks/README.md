<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# betterleaks/betterleaks

<!-- BEGIN modules -->

| Module                 | Path                                 | What it is                                                                                                                                                                   |
| :--------------------- | :----------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `betterleaks`          | [`cmd/betterleaks`](cmd/betterleaks) | A Dagger module for betterleaks, which finds secrets in code and Git history, built from source at the commit of the tag pinned in pinned.go, with one method per subcommand |
| `betterleaks-validate` | [`cmd/validate`](cmd/validate)       | A Dagger module that checks the workspace, the commits a change adds, and its whole history, for secrets with betterleaks                                                    |

<!-- END modules -->

## betterleaks-validate

The `betterleaks-validate/secrets` check scans the files Git would commit with
betterleaks's default rules, extended by the workspace's
[`.betterleaks.toml`](../../../.betterleaks.toml). That file allows only values
that hold no secret: a Dagger secret reference such as `env://GITHUB_TOKEN`,
credentials in a test's URL on the `.invalid` domain, which never resolves, and
the digest of a generated file in a `.dagger-generated.json`. A finding fails
the check and is printed with its rule, file and line, the secret redacted. No
finding is sent to a provider to validate it.

That check reads the files, so a secret one commit of a change adds and a later
one removes passes it, though it stays in the history. The
`betterleaks-validate/commits` check scans the commits a change adds with
betterleaks's `git` subcommand, the same rules and the same redaction, in the
repository's own history: of a merge, such as the one a forge checks a pull
request at, every commit it brings in over its first parent, and of any other
commit, HEAD alone, as the commit-message checks read them. The `betterleaks`
module installs Git, pinned in its `pinned.go`, for that subcommand.

A commit is scanned once by that check, with the rules of its day. The
`betterleaks-validate/history` check scans every commit again, so a rule added
since, or brought by a later betterleaks, finds a secret in a commit that
passed. It takes seconds here, and refuses a shallow clone, which lacks commits.
A commit others build on can't be changed: revoke the secret it holds, then let
that one finding pass in `.betterleaks.toml`, with a description that says why.
Naming the rule and the file beside the commit leaves the rest of it scanned:

```toml
[[allowlists]]
description = "A test token, revoked on 2026-01-02."
condition = "AND"
targetRules = ["<rule>"]
commits = ["<commit id>"]
paths = ['^path/to/the/file$']
```

The pin of betterleaks stays below v2, by
[a Transformer](krm/transformers/khres.dev/git/git/resources.yaml): v2 builds
its command line with kong, which no generator reads yet
([#607](https://github.com/khrisrichardson/khres/issues/607)).

## Running it

<!-- BEGIN running -->

| Command                                                                                  | What it does                                                          |
| :--------------------------------------------------------------------------------------- | :-------------------------------------------------------------------- |
| [`dagger call betterleaks --help`](cmd/betterleaks)                                      | lists the functions of `betterleaks`                                  |
| [`dagger call betterleaks-validate --help`](cmd/validate)                                | lists the functions of `betterleaks-validate`                         |
| [`dagger check betterleaks-validate/commits`](cmd/validate/main.go#L130)                 | fails when betterleaks finds a secret in a commit HEAD adds           |
| [`dagger check betterleaks-validate/history`](cmd/validate/main.go#L199)                 | fails when betterleaks finds a secret in any commit of HEAD's history |
| [`dagger check betterleaks-validate/planted`](cmd/validate/planted.go#L56)               | fails when a check of this module misses a planted problem            |
| [`dagger check betterleaks-validate/secrets`](cmd/validate/main.go#L60)                  | fails when betterleaks finds a secret in a file of the workspace      |
| [`dagger generate --generator=betterleaks/bindings -y`](cmd/betterleaks/bindings.go#L39) | regenerates commands.gen.go from the pinned betterleaks               |
| `dagger generate --generator=betterleaks/wolfi-lock -y`                                  | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins,  |

| Package                              | Pinned by               | Verified by                                    | Value                                                   |
| :----------------------------------- | :---------------------- | :--------------------------------------------- | :------------------------------------------------------ |
| `pkg:apk/wolfi/git`                  | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `2.98.0-r0`                                             |
| `pkg:github/betterleaks/betterleaks` | `git/git`, by commit    | the commit it names, which a build checks out  | `v1.10.1@sha1:39d5bdcf34db54e944facac5cf6e8b03db5e2b99` |

<!-- END running -->
