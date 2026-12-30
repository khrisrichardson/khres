<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# koalaman/shellcheck

<!-- BEGIN modules -->

| Module                | Path                               | What it is                                                                                                                          |
| :-------------------- | :--------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------- |
| `shellcheck`          | [`cmd/shellcheck`](cmd/shellcheck) | A Dagger module for ShellCheck, the shell script linter, from the static binary of its GitHub release, pinned in pinned.go          |
| `shellcheck-validate` | [`cmd/validate`](cmd/validate)     | A Dagger module that checks every hand-written shell script of the workspace, and the shell blocks of its Markdown, with ShellCheck |

<!-- END modules -->

`shellcheck-validate/scripts` checks the scripts [shfmt](../../mvdan/sh) finds,
by extension or by a shebang that names a shell. Each script is a check of its
own, keyed by its path, which holds only the script and ShellCheck's
configuration, so a caller that checks only what a change touched selects those
scripts, with `--shellcheck-validate-script=<path>`, and a script's check runs
again only when the script changes.

`shellcheck-validate/documents` checks the shell blocks of each hand-written
Markdown file, which a reader pastes as they are: every fenced block whose
language is `bash`, `sh` or `shell`, each as a script of its own. A finding is
at its line of the Markdown file.

`shellcheck-validate/scripts/suppressions` holds each `# shellcheck disable=` in
a script to three rules: it names each rule it silences, gives its reason after
a `#` on the same line, and hides a finding ShellCheck would otherwise have.
[`actionlint-validate`](../../rhysd/actionlint) holds those in the `run:` steps
of workflows and composite actions to the same rules, with the same package,
[`pkg/directive`](pkg/directive). Nothing holds one in Markdown to them.

A directive meant to be removed later says so in its reason, by any of
`pending:`, `owner:` and `exp:`, and must then have all three. It fails after
its date:

```bash
# shellcheck disable=SC2086 # pending: #123 owner:name exp:2027-03-01
```

A reason with none of them stands for good, as nothing can tell that it is of a
temporary directive.

ShellCheck ignores a key it does not know in a `.shellcheckrc` without a word,
and so a value it does not know, such as a shell's. The check asks it about each
line of the file that governs the script, as a directive in a script of its own,
where it does say so, and could not run when one is unknown: a misspelled key
would leave the script held to other rules than the file says.

ShellCheck is installed from a release asset no signature vouches for. It is
written in Haskell, so the tool generators, which write modules for Go CLIs and
npm packages, cannot write this one, and every way it installs a tool is closed:
Wolfi packages neither ShellCheck nor a Haskell compiler to build it from
source, and ShellCheck signs none of its releases. So the module is written by
hand, and installs the release asset by its pinned digest, the one GitHub
records for it, which [`cli/cli`](../../cli/cli) keeps current with an asset
pattern:

```yaml
GITHUB_COM_KOALAMAN_SHELLCHECK_RELEASES_LATEST_DOWNLOAD_SHELLCHECK_LINUX_X86_64_TAR_GZ: v0.12.0@sha256:11b36723… # kpt-set: ${https://github.com/koalaman/shellcheck/releases/latest/download/shellcheck-*.linux.x86_64.tar.gz}
```

The digest fixes the bytes, so an asset swapped after the pin fails the
download, but nothing says who built them. The rule for ShellCheck in
[`policy.yaml`](../../sigstore/cosign/policy.yaml) skips signature verification
and says so.

```bash
dagger check shellcheck-validate/scripts
dagger check shellcheck-validate/scripts --shellcheck-validate-script=scripts/example.sh
dagger check shellcheck-validate/documents --shellcheck-validate-document=README.md
dagger call shellcheck --source=. with-exec --args=scripts/example.sh ctr stdout
```

## Library

<!-- BEGIN library -->

| Package                          | What it does                                                                                                      | Plain Go |
| :------------------------------- | :---------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/directive`](pkg/directive) | Judges the directives that silence ShellCheck, # shellcheck disable=, in a script or in a file that holds scripts | yes      |

<details><summary>go get modules/koalaman/shellcheck/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/koalaman/shellcheck/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/suppression@$COMMIT"
```

</details>

<details><summary>pkg/directive</summary>

Package directive judges the directives that silence ShellCheck, # shellcheck
disable=, in a script or in a file that holds scripts.

Each must name the rules it silences, say why on its own line, and hide a
finding. A temporary one, which says any of pending:, owner: or exp:, must say
all three, and expires after its date. Whether a line is a directive, and
whether it hides anything, is ShellCheck's to say, so a caller runs it on what
this package writes: Probe and Probes, for the first, and Trials, for the
second.

</details>

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                                     | What it does                                                                |
| :------------------------------------------------------------------------------------------ | :-------------------------------------------------------------------------- |
| [`dagger call shellcheck --help`](cmd/shellcheck)                                           | lists the functions of `shellcheck`                                         |
| [`dagger call shellcheck-validate --help`](cmd/validate)                                    | lists the functions of `shellcheck-validate`                                |
| [`dagger check shellcheck-validate/documents/shell-blocks`](cmd/validate/documents.go#L83)  | fails when ShellCheck finds a problem in a shell block of the Markdown file |
| [`dagger check shellcheck-validate/planted`](cmd/validate/planted.go#L58)                   | fails when a check of this module misses a planted problem                  |
| [`dagger check shellcheck-validate/scripts/lint`](cmd/validate/main.go#L91)                 | fails when ShellCheck finds a problem in the script or cannot check it      |
| [`dagger check shellcheck-validate/scripts/suppressions`](cmd/validate/suppressions.go#L54) | fails when a ShellCheck directive has no rule, no reason or nothing to hide |

| Package                                                                      | Pinned by | Verified by                                                         | Value                                                                             |
| :--------------------------------------------------------------------------- | :-------- | :------------------------------------------------------------------ | :-------------------------------------------------------------------------------- |
| `pkg:github/koalaman/shellcheck?file_name=shellcheck-*.linux.aarch64.tar.gz` | `cli/cli` | [unsigned: its digest alone](../../sigstore/cosign/policy.yaml#L49) | `v0.12.0@sha256:67c620344c90f87fe229844d537bc45499c9e6bb93efeb136d0ccf05b6f51aed` |
| `pkg:github/koalaman/shellcheck?file_name=shellcheck-*.linux.x86_64.tar.gz`  | `cli/cli` | [unsigned: its digest alone](../../sigstore/cosign/policy.yaml#L49) | `v0.12.0@sha256:11b3672390576d2dc9d7172d52d51a90f917100b07e0f840a1a96bcc6bc9294e` |

<!-- END running -->
