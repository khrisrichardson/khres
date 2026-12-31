<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Accepted vulnerabilities

[`accepted.openvex.json`](accepted.openvex.json) is an
[OpenVEX](https://openvex.dev) document of the known vulnerabilities this
repository accepts in what it pins, each with why. Each statement says a product
is `not_affected` by one vulnerability: a prebuilt binary, as
`pkg:generic/<file name>`; a crate, by the dependencies its published
`Cargo.lock` locks, as `pkg:cargo/<name>`; or an npm tool, by what its
`package-lock.json` locks, as `pkg:npm/<name>` of a package the lock installs at
its root.

`vuln-validate`'s `binaries`, `crates` and `npm` checks read it, as they read
every OpenVEX document of the workspace, and fail on a vulnerability no
statement accepts and on a statement that no longer holds.
`vuln-transform/accepted`, which the document names as its `tooling`, drops such
statements in the weekly upgrade. It never adds one: accepting a vulnerability
takes a person, and a reason, so a new one is written here by hand, with its
`impact_statement`, and the document's `version` and `last_updated` move with
it.

The table below is generated from it:

<!-- BEGIN vulnerabilities -->

| Pin  | Vulnerabilities | Why they are accepted |
| :--- | :-------------- | :-------------------- |
| none |                 |                       |

<!-- END vulnerabilities -->
