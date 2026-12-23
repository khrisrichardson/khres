# betterleaks/betterleaks

<!-- BEGIN modules -->

| Module                 | Path                                 | What it is                                                                                                                                                                  |
| :--------------------- | :----------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `betterleaks`          | [`cmd/betterleaks`](cmd/betterleaks) | A Dagger module for betterleaks, which finds secrets in code and Git history, built from source at the commit of the tag pinned in env.yaml, with one method per subcommand |
| `betterleaks-validate` | [`cmd/validate`](cmd/validate)       | A Dagger module that checks the workspace, and the commits a change adds, for secrets with betterleaks                                                                      |

<!-- END modules -->

## betterleaks-validate

The `betterleaks-validate/secrets` check scans the files Git would commit with
betterleaks's default rules, extended by the workspace's
[`.betterleaks.toml`](../../../.betterleaks.toml). That file allows only values
that name a secret without holding one: a Dagger secret reference such as
`env://GITHUB_TOKEN`, and credentials in a test's URL on the `.invalid` domain,
which never resolves. A finding fails the check and is printed with its rule,
file and line, the secret redacted. No finding is sent to a provider to validate
it.

That check reads the files, so a secret one commit of a change adds and a later
one removes passes it, though it stays in the history. The
`betterleaks-validate/commits` check scans the commits a change adds with
betterleaks's `git` subcommand, the same rules and the same redaction, in the
workspace's own history: of a merge, such as the one a forge checks a pull
request at, every commit it brings in over its first parent, and of any other
commit, HEAD alone, as the commit-message checks read them. The `betterleaks`
module installs Git, pinned in its `env.yaml`, for that subcommand. A scan of
every commit takes the workspace's allowlist by name too, since the `git`
subcommand does not load it on its own:

```bash
dagger call betterleaks --source=. git \
	with-exec --args=--log-opts=--all,--redact,--config=.betterleaks.toml stdout
```

The pin of betterleaks stays below v2, by
[a Transformer](krm/transformers/khres.dev/git/git/resources.yaml): v2 builds
its command line with kong, which no generator reads yet
([#607](https://github.com/khrisrichardson/khres/issues/607)).

## Running it

<!-- BEGIN running -->

| Command                                                                                  | What it does                                                        |
| :--------------------------------------------------------------------------------------- | :------------------------------------------------------------------ |
| [`dagger call betterleaks --help`](cmd/betterleaks)                                      | lists the functions of `betterleaks`                                |
| [`dagger call betterleaks-validate --help`](cmd/validate)                                | lists the functions of `betterleaks-validate`                       |
| [`dagger check betterleaks-validate/commits`](cmd/validate/main.go#L121)                 | fails when betterleaks finds a secret in a commit HEAD adds         |
| [`dagger check betterleaks-validate/secrets`](cmd/validate/main.go#L60)                  | fails when betterleaks finds a secret in a file of the workspace    |
| [`dagger generate --generator=betterleaks/bindings -y`](cmd/betterleaks/bindings.go#L39) | regenerates commands.gen.go from the pinned betterleaks             |
| `dagger generate --generator=betterleaks/wolfi-lock -y`                                  | writes apk.lock.json, the lock of the Wolfi packages env.yaml pins, |

| Pin                                              | Pinned by               | Verified by                                    | Value                                                   |
| :----------------------------------------------- | :---------------------- | :--------------------------------------------- | :------------------------------------------------------ |
| `https://github.com/betterleaks/betterleaks.git` | `git/git`, by commit    | the commit it names, which a build checks out  | `v1.10.1@sha1:39d5bdcf34db54e944facac5cf6e8b03db5e2b99` |
| `https://packages.wolfi.dev/os?name=git`         | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `2.56.1-r4`                                             |

<!-- END running -->
