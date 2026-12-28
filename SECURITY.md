<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Security

Report a vulnerability privately, through GitHub's
[private vulnerability reporting](https://github.com/khrisrichardson/khres/security/advisories/new),
not in an issue or a pull request. Say what is affected, how to reproduce it,
and what it allows. The report stays private to the maintainer until an advisory
publishes it, once a fix has merged.

## What is in scope

- The tool modules under `modules/`, and what they check, build and sign.
- The workflows under `.github/`, and what they may write: the images on
  ghcr.io, their signatures and attestations, the cache, and the upgrade branch.
- The images each release publishes.

A vulnerability in a tool a module runs belongs to that tool's project. Once a
release fixes it, the weekly upgrade moves the pin, and
`vuln-validate/modules/vulnerabilities` fails on a reachable vulnerability a
tagged release fixes until it does.

## Versions

The newest release is supported, and main is, as the next release. Only a
release publishes images: each week in which a feature, a fix or a breaking
change landed, [a release](https://github.com/khrisrichardson/khres/releases)
tags main's newest commit, once its checks pass, publishes its images, tagged
with the version, and carries each image's provenance, as the decision
[releases are cut weekly, from the commits](docs/decisions/0012-releases-are-cut-weekly-from-the-commits.md)
says. A fix reaches the images with the next week's release, or at once, by a
release cut by hand.
