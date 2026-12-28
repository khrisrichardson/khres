<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# zizmorcore/zizmor

<!-- BEGIN modules -->

| Module            | Path                           | What it is                                                                                                                       |
| :---------------- | :----------------------------- | :------------------------------------------------------------------------------------------------------------------------------- |
| `zizmor`          | [`cmd/zizmor`](cmd/zizmor)     | A Dagger module for zizmor, the security auditor of GitHub Actions, from the Wolfi package zizmor pinned in pinned.go            |
| `zizmor-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that audits the workspace's GitHub Actions workflows, composite actions and Dependabot configuration with zizmor |

<!-- END modules -->

[zizmor](https://docs.zizmor.sh) looks for security problems in the use of
GitHub Actions. `zizmor-validate/audit` runs it on every workflow, composite
action and Dependabot configuration of the workspace. For example, it fails on a
script that an issue's title is written into, on `pull_request_target`, and on
an action used by a tag, which can move.

It reports what zizmor's regular persona does, whatever the severity. The
stricter personas mostly report style.

```bash
dagger check zizmor-validate/audit
```

A file zizmor cannot read fails the check too. It holds a Dependabot
configuration to that file's schema, so a misspelled setting is why the check
could not run.

zizmor runs offline, so a commit that passes keeps passing. That leaves out the
audits that ask GitHub, such as whether an action's version has a known
vulnerability.

[`.github/zizmor.yml`](../../../.github/zizmor.yml) turns an audit off for the
whole workspace. zizmor says nothing of an audit misspelled there, which stays
on. A comment accepts one finding where it is, with its reason after the
brackets:

```yaml
- package-ecosystem: gomod # zizmor: ignore[dependabot-cooldown] no version updates
```

[`actionlint-validate`](../../rhysd/actionlint) checks that the same files are
correct, and finds one security problem zizmor does too, a script an outsider's
text is written into. Each composite action's steps are checked by both.

## Running it

<!-- BEGIN running -->

| Command                                                               | What it does                                                            |
| :-------------------------------------------------------------------- | :---------------------------------------------------------------------- |
| [`dagger call zizmor --help`](cmd/zizmor)                             | lists the functions of `zizmor`                                         |
| [`dagger call zizmor-validate --help`](cmd/validate)                  | lists the functions of `zizmor-validate`                                |
| [`dagger check zizmor-validate/audit`](cmd/validate/main.go#L58)      | fails when zizmor finds a security problem in the use of GitHub Actions |
| [`dagger check zizmor-validate/planted`](cmd/validate/planted.go#L42) | fails when a check of this module misses a planted problem              |
| `dagger generate --generator=zizmor/wolfi-lock -y`                    | writes apk.lock.json, the lock of the Wolfi packages pinned.go pins,    |

| Package                | Pinned by               | Verified by                                    | Value       |
| :--------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `pkg:apk/wolfi/zizmor` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `1.33.1-r1` |

<!-- END running -->
