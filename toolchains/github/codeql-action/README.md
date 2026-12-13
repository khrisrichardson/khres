# github/codeql-action

<!-- BEGIN modules -->

| Module                   | Path                           | What it is                                                                                                             |
| :----------------------- | :----------------------------- | :--------------------------------------------------------------------------------------------------------------------- |
| `codeql`                 | [`cmd/codeql`](cmd/codeql)     | A Dagger module for the CodeQL CLI, from the Actions-only bundle of github/codeql-action's release, pinned in env.yaml |
| `codeql-action-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that analyzes the workspace's GitHub workflows and actions with CodeQL, as the codeql workflow does    |

<!-- END modules -->

`codeql-action-validate/actions` runs the CodeQL queries that the `codeql`
workflow runs on the workflows and the local actions, so a flaw the pull
request's scan would report fails a local `dagger check` first. It analyzes
`.github/` with the Actions extractor, which needs no build, and the default
code-scanning suite, and fails on any result, each printed with its file, line
and rule. It runs only locally: its `Files` say `Covered`, since the workflow
runs the same queries in CI, so `transform plan` gives it no job.

CodeQL is installed from the Actions-only bundle `codeql-action` releases as
`codeql-bundle-v<version>`: the CLI and the Actions queries, 97 MB against the
whole bundle's 560 MB. CodeQL is not open source, so Wolfi does not package it,
and `dagger-generate`, which writes modules for Go CLIs and npm packages, cannot
write this one. The module is written by hand and installs the asset by its
pinned digest, which [`cli/cli`](../../cli/cli) keeps current. A `Transformer`
in [`krm/transformers`](krm/transformers/khres.dev/cli/cli/resources.yaml) makes
the pin follow the bundle that the `codeql-action` release the workflows pin
adopts, as its `src/defaults.json` names it, rather than the repository's latest
release, which is the action's own:

```yaml
GITHUB_COM_GITHUB_CODEQL_ACTION_RELEASES_LATEST_DOWNLOAD_CODEQL_BUNDLE_ACTIONS_LINUX64_TAR_ZST: codeql-bundle-v2.27.6@sha256:3cbe676d… # kpt-set: ${https://github.com/github/codeql-action/releases/latest/download/codeql-bundle-actions-linux64.tar.zst}
```

GitHub attests the asset only as part of an immutable release of
`github/codeql-action`, which says nothing of what built it, so the digest is
all that fixes its bytes. The rule for it in
[`policy.yaml`](../../sigstore/cosign/policy.yaml) skips signature verification
and says so.

So this check runs the bundle the pull request's scan runs, with the same
queries. The bundle waits for the release-age floor only as the action's pin
does.

The bundle is built for `linux/amd64` alone, so on an engine for any other
platform the check fails and says so.

```bash
dagger check codeql-action-validate/actions
dagger call codeql --source=. with-exec --args=version ctr stdout
```

## Running it

<!-- BEGIN running -->

| Command                                                                   | What it does                                                   |
| :------------------------------------------------------------------------ | :------------------------------------------------------------- |
| [`dagger call codeql --help`](cmd/codeql)                                 | lists the functions of `codeql`                                |
| [`dagger call codeql-action-validate --help`](cmd/validate)               | lists the functions of `codeql-action-validate`                |
| [`dagger check codeql-action-validate/actions`](cmd/validate/main.go#L48) | fails when CodeQL finds a flaw in a workflow or a local action |

| Pin                                                                                                      | Pinned by               | Verified by                                                         | Value                                                                                           |
| :------------------------------------------------------------------------------------------------------- | :---------------------- | :------------------------------------------------------------------ | :---------------------------------------------------------------------------------------------- |
| `https://github.com/github/codeql-action/releases/latest/download/codeql-bundle-actions-linux64.tar.zst` | `cli/cli`               | [unsigned: its digest alone](../../sigstore/cosign/policy.yaml#L44) | `codeql-bundle-v2.27.6@sha256:3cbe676d1ed731d0befbdc9fb6637c8957e8e3ac389adbc3d75a6cb9f2cc20cc` |
| `https://packages.wolfi.dev/os?name=zstd`                                                                | `alpinelinux/apk-tools` | its repository's signing key, which apk checks                      | `1.6.0-r0`                                                                                      |

<!-- END running -->
