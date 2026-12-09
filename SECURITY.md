# Security

Report a vulnerability privately, through GitHub's
[private vulnerability reporting](https://github.com/khrisrichardson/khres/security/advisories/new),
not in an issue or a pull request. Say what is affected, how to reproduce it,
and what it allows. The report stays private to the maintainer until an advisory
publishes it, once a fix has merged.

## What is in scope

- The toolchains and their modules under `toolchains/`, and what they check,
  build and sign.
- The workflows under `.github/`, and what they may write: the images on
  ghcr.io, their signatures and attestations, the cache, and the upgrade branch.
- The images published from main, and the cluster configuration under
  `clusters/`.

A vulnerability in a tool a toolchain runs belongs to that tool's project. Once
a release fixes it, the weekly upgrade moves the pin, and
`vuln-validate/vulnerabilities` fails on a reachable vulnerability a tagged
release fixes until it does.

## Versions

Only main is supported. Nothing is released apart from it: each image published
from main is the newest, and a fix reaches it as main's next push.
