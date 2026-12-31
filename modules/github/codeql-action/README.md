<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# github/codeql-action

<!-- BEGIN modules -->

| Module                   | Path                           | What it is                                                                                                                                         |
| :----------------------- | :----------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------- |
| `codeql`                 | [`cmd/codeql`](cmd/codeql)     | A Dagger module for the CodeQL CLI, from the one-language bundles of github/codeql-action's release, pinned in pinned.go                           |
| `codeql-action-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that analyzes the workspace's GitHub workflows and actions, and on demand its Go modules, with CodeQL, as the codeql workflow does |

<!-- END modules -->

`codeql-action-validate` runs the CodeQL queries that the `codeql` workflow
runs, so a flaw the pull request's scan would report shows locally first:

- **`actions`**, a function you call, analyzes `.github/` with the Actions
  extractor, which needs no build. It is not a check, so CI never runs it: the
  workflow runs the same queries on each pull request.
- **`go`**, a function you call, analyzes every Go module as one database, as
  the workflow does, so a flow is followed across the modules a module replaces
  and each package is extracted once. It installs the Go bundle, which the
  `codeql` module's `Bundle` returns, in the container of the workspace's Go
  toolchain, from [`golang`](../../golang/go), which the extractor builds each
  module with. It is not a check: any Go change affects its one database, which
  took 13 minutes in a full `dagger check` whose other checks were done in 6,
  and the workflow runs the same queries on each pull request. A check per
  module would run only the modules a change affects, but it extracts a replaced
  module again in each module that replaces it, and dozens of CodeQL processes
  at once saturate the engine: on a 24-core machine, 46 of the 88 modules took
  77 minutes.

Each runs the language's `security-extended` suite, the default code-scanning
suite with the security queries of lower precision or severity, and fails on any
result, printed with its file, line and rule. Its receipt names each file that
CodeQL says it read.

It could not run, and names what is missing, when CodeQL analyzed only part of
the code, as where it can't load a package. CodeQL itself exits 0 then, and says
so in its SARIF log. The packages it loads are also those of required modules,
so the module takes the
[private ones](../../golang/go/README.md#private-modules) by its `private` and
`privateModules` settings.

**A pass of `actions` doesn't cover a workflow that is not valid YAML.** CodeQL
reads what it can of one, lists it as read, and says nothing of the rest.
[`actionlint-validate`](../../rhysd/actionlint) finds those.

`codeql-action-validate/planted` runs both functions on planted code, so a
bundle whose log says something another way can't make them pass over flaws.

CodeQL is installed from the one-language bundles that `codeql-action` releases
as `codeql-bundle-v<version>`: the CLI and one language's queries, 92 MB for
Actions and 109 MB for Go against the whole bundle's 533 MB. CodeQL is not open
source, so Wolfi does not package it, and the tool generators, which write
modules for Go CLIs and npm packages, cannot write this one. The module is
written by hand and installs each asset by its pinned digest, which
[`cli/cli`](../../cli/cli) keeps current. A `Transformer` per bundle in
[`krm/transformers`](krm/transformers/khres.dev/cli/cli/resources.yaml) makes
its pin follow the bundle that the `codeql-action` release the workflows pin
adopts, as its `src/defaults.json` names it, rather than the repository's latest
release, which is the action's own:

```yaml
GITHUB_COM_GITHUB_CODEQL_ACTION_RELEASES_LATEST_DOWNLOAD_CODEQL_BUNDLE_ACTIONS_LINUX64_TAR_ZST: codeql-bundle-v2.27.6@sha256:3cbe676d… # kpt-set: ${https://github.com/github/codeql-action/releases/latest/download/codeql-bundle-actions-linux64.tar.zst}
```

GitHub attests each asset only as part of an immutable release of
`github/codeql-action`, which says nothing of what built it, so the digest is
all that fixes its bytes. The rule for it in
[`policy.yaml`](../../sigstore/cosign/policy.yaml) skips signature verification
and says so.

So these run the bundles the pull request's scan runs, with the same queries. A
bundle waits for the release-age floor only as the action's pin does.

The bundles are built for `linux/amd64` alone, so on an engine for any other
platform they fail and say so.

```bash
dagger check codeql-action-validate/actions
dagger call codeql-action-validate go
dagger call codeql --source=. with-exec --args=version ctr stdout
dagger call codeql bundle --language=go entries
```

## Running it

<!-- BEGIN running -->

| Command                                                                      | What it does                                                         |
| :--------------------------------------------------------------------------- | :------------------------------------------------------------------- |
| [`dagger call codeql --help`](cmd/codeql)                                    | lists the functions of `codeql`                                      |
| [`dagger call codeql-action-validate --help`](cmd/validate)                  | lists the functions of `codeql-action-validate`                      |
| [`dagger check codeql-action-validate/planted`](cmd/validate/planted.go#L61) | fails when a function of this module misses a planted flaw           |
| `dagger generate --generator=codeql/wolfi-lock -y`                           | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins, |

| Package                                                                           | Pinned by               | Verified by                                                         | Value                                                                                           |
| :-------------------------------------------------------------------------------- | :---------------------- | :------------------------------------------------------------------ | :---------------------------------------------------------------------------------------------- |
| `pkg:apk/wolfi/zstd`                                                              | `alpinelinux/apk-tools` | its repository's signing key, which apk checks                      | `1.6.0-r0`                                                                                      |
| `pkg:github/github/codeql-action?file_name=codeql-bundle-actions-linux64.tar.zst` | `cli/cli`               | [unsigned: its digest alone](../../sigstore/cosign/policy.yaml#L55) | `codeql-bundle-v2.27.7@sha256:c6adcfa0f826514a1540ab4b04a0e0f9ce5a8a202f4de239469e89f1bc1a773e` |
| `pkg:github/github/codeql-action?file_name=codeql-bundle-go-linux64.tar.zst`      | `cli/cli`               | [unsigned: its digest alone](../../sigstore/cosign/policy.yaml#L55) | `codeql-bundle-v2.27.7@sha256:2061b1a25d8584518de74adc79b5e37c60a68da2c428428596fd8c2784bcb168` |

<!-- END running -->
