<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Threat model

The engine runs tools named by whatever repository uses it, on that repository's
files, with that repository's secrets. This document names what it trusts, where
each trust boundary is, and the check or design choice that holds each one. A
boundary with no check is listed as a gap, with the issue that closes it.

## What is protected

- **The repository's files.** A generator may write only what it declares, and
  nothing may change a file people review without that change showing in review.
- **The secrets a run is given**: registry and forge tokens, the signing
  identity, keys.
- **What a release publishes**: images, their signatures, SBOMs and provenance,
  which other people run.
- **The verdict.** A check that passes must have examined what it claims to,
  with the tool it claims to have run.

## Who is not trusted

- **Upstream projects and registries.** A tag can move, an archive can be
  replaced, a package can be rebuilt, and a release can carry a vulnerability.
- **The content of a pull request**, including one from a fork: its files, its
  generators, its checks and its CI changes.
- **Text a tool reads**: YAML, Go source, tool output and registry responses,
  any of which can be malformed or hostile.

Trusted, and named as such: the Dagger engine and CLI at their pinned versions,
Go's toolchain, the forge's runners and its identity service, and Sigstore's
public-good instance.

## Boundaries

| #   | Boundary                         | Threat (STRIDE)                                                                    | What holds it                                                                                                                                                                                                                                                                                                                                                      |
| :-- | :------------------------------- | :--------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Upstream artifacts into a build  | Tampering: a moved tag, a replaced archive, a rebuilt package                      | Every input is pinned by digest, commit or exact version, and a moved tag fails the run ([every input is content-addressed and committed](decisions/0004-every-input-is-content-addressed.md)). Checksums are committed, never fetched beside the archive.                                                                                                         |
| 2   | Upstream artifacts into a build  | Spoofing: an artifact from someone other than its publisher                        | `cosign-validate/signatures` checks every pinned image and file against a policy in the node's format, with the node's own verifier. Each unsigned exception is a policy rule with its reason.                                                                                                                                                                     |
| 3   | Upstream artifacts into a build  | Elevation: a known vulnerability in a pinned binary                                | Each pinned binary is read with `govulncheck -mode binary`, and an accepted finding expires once a release fixes it ([judge the binary that ships, not the dependencies it declares](decisions/0006-judge-the-binary-that-ships.md)).                                                                                                                              |
| 4   | Generator into the working tree  | Tampering: a generator writes outside what it owns                                 | A reconcile checks each changeset against the generator's declared outputs before applying it, and two declarations of one part fail before anything runs (`ownership.Check`, `ownership.Conflicts`).                                                                                                                                                              |
| 5   | Generator into the working tree  | Repudiation: a generated change passes review unseen                               | Every generated file is marked `linguist-generated`, and its staleness check fails a hand edit, so a generated file changes only through its generator. `reconcile/marks` fails on a file marked so that no generator writes. A file that follows the network has no such check on a change; `pins/advisories-edited` asks the sources of `advisories.json` again. |
| 6   | Check into its inputs            | Tampering: a check reads more than it declares, so a change it depends on skips it | A collection's item is built from its declaration and reads nothing else ([a check holds what it reads](decisions/0011-a-check-holds-what-it-reads.md)); `daggerkind` refuses a check that reads the Dagger workspace outside its declared inputs.                                                                                                                 |
| 7   | Check into the network           | Tampering: a verdict follows the network without saying so                         | **Gap.** `Network` is declared per check and decides when it runs, but nothing stops an undeclared check from reaching the network.                                                                                                                                                                                                                                |
| 8   | Pull request into CI             | Elevation: fork code runs with write access or secrets                             | A pull request from a fork gets a read-only token and no secrets. Every job declares its permissions. Only main's runs keep caches, and only the publish job, from main's checkout, may push or delete them.                                                                                                                                                       |
| 9   | Cache into a later run           | Tampering: a poisoned cache feeds main's build                                     | Only main's runs save caches, and a pull request's run only restores main's, so main never restores a cache a pull request wrote. Go's build cache trusts its entries, so a cache is exactly as trusted as the main run that saved it.                                                                                                                             |
| 10  | Release into consumers           | Spoofing and tampering: an image not built from this source                        | Builds are reproducible and checked from scratch; images are signed keyless by a reusable workflow, and their provenance is attested by a job that runs none of the build ([reproducible builds, attested by a workflow that runs none of them](decisions/0008-reproducible-and-attested-by-an-isolated-workflow.md)).                                             |
| 11  | Secrets into a run               | Information disclosure: a secret in a log, a file or a layer                       | Secrets are passed as Dagger `Secret`s, which Dagger scrubs from logs and keeps out of image layers. **Gap:** nothing yet refuses a secret typed as a string, or a `Plaintext` call outside an allowlist.                                                                                                                                                          |
| 12  | Tool output into a parser        | Tampering and denial of service: malformed input crashes or misleads a parser      | Parsers are typed Go over syntax trees and YAML nodes, and fuzz tests give the parsers of external text malformed input. **Gap, accepted:** nothing asks a new parser for one.                                                                                                                                                                                     |
| 13  | The Dagger engine and CLI        | Spoofing: an engine or CLI not built by Dagger                                     | **Gap, accepted.** Dagger signs neither. Both are pinned by digest and checksum, so they are immutable, but nothing verifies who built them ([the gaps](gaps.md)).                                                                                                                                                                                                 |
| 14  | A local `dagger generate`        | Tampering: Dagger applies a changeset without the ownership check                  | Each generator of this repository refuses a changeset outside its declared outputs, however it runs, and the `daggerkind` linter refuses one that does not hold itself to them. A reconcile checks each again, against every generator's declarations.                                                                                                             |
| 15  | Pull request into its own checks | Elevation: a change grants itself what a check refuses, by an allow list or a rule | **Gap.** Allow lists, signature rules and settings are read from the tree that is judged. Until they are read from the protected base, a person has to review each change to them.                                                                                                                                                                                 |

## Gaps

| Boundary | Gap                                               | Issue                                                       |
| :------- | :------------------------------------------------ | :---------------------------------------------------------- |
| 7        | Network access is declared, not enforced          | [#205](https://github.com/khrisrichardson/khres/issues/205) |
| 11       | Secrets as strings and stray `Plaintext` calls    | [#201](https://github.com/khrisrichardson/khres/issues/201) |
| 12       | A new parser without a fuzz test                  | accepted: no check can tell what parses external text       |
| 13       | Unsigned Dagger engine and CLI                    | accepted until Dagger signs them; see [the gaps](gaps.md)   |
| 15       | A check's allow lists come from the judged change | [#521](https://github.com/khrisrichardson/khres/issues/521) |

## Keeping this current

A change that adds a kind of input, a secret, a published artifact or a workflow
permission adds or updates its row here, and a new gap names the issue that
closes it.
