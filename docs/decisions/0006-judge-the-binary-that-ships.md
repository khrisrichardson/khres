<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 6. Judge the binary that ships, not the dependencies it declares

## Context

Supply-chain tooling mostly reasons about what a build declares: the modules in
a `go.mod`, the packages in an image, matched against advisories by name and
version. For Go that over-reports. A module can be required for one package
while its vulnerable package is not imported, and a vulnerable function can be
linked into nothing because nothing calls it. Every such finding is noise that
someone must triage, and triage that keeps ending in "not reachable" teaches
people to accept findings unread.

Go gives a better answer. Its linker keeps only the functions a program can
reach, and a binary records the modules it was built from, so the binary itself
says what can run. That is also the honest subject of a statement to a consumer:
they run the binary, not the `go.mod`.

## Decision

Every judgment about vulnerabilities and cryptography is made about the binary
that ships, read in process.

- **Vulnerabilities in the workspace's own code** fail only when the code
  reaches them: `vuln-validate/modules/vulnerabilities` runs govulncheck in each
  module, as a check of its own.
- **Vulnerabilities in pinned prebuilt binaries**, every Go binary of every
  pinned Wolfi package and GitHub release asset, are read with
  `govulncheck -mode binary`: each was built with whatever Go and dependencies
  its packager chose, and its symbol table shows what it can reach.
- **Vulnerabilities in a release's archive are listed, and fail nothing.** A
  Wolfi package or a release's plain binary that has one can be replaced by a
  build of the workspace's own, so it fails. An archive comes whole from the
  project that built it, and the one thing to do is to take its next release, so
  a failure would ask for what nobody here can do. The form of the pin decides
  which it is, and no list of names. An archive that could not be read, or whose
  vulnerabilities could not be looked up, still fails the check: only what was
  read is listed.
- **Accepted findings expire.** A reachable vulnerability that no tagged release
  fixes yet may be accepted by an OpenVEX statement that the binary is
  `not_affected`, with why, in any OpenVEX document of the workspace, such as
  this repository's [`accepted.openvex.json`](../../vex/accepted.openvex.json).
  The check of each pinned package, `vuln-validate/binaries/vulnerabilities`,
  fails on such a statement once a tagged release fixes the vulnerability, and
  `vuln-validate/accepted-binaries` once no binary reaches it, so the statements
  do not outlive their findings.
- **Statements to consumers** come from the same reading: an OpenVEX document of
  a binary, govulncheck's statement of whether each known vulnerability of an
  included module is reachable, and a CycloneDX CBOM of the algorithms and
  protocols the binary can run, from its symbols.

## Alternatives

- **Image scanners matching packages to advisories**, such as grype on an SBOM.
  Their best case is breadth: every ecosystem in an image, not only Go. For Go
  they report what is present, not what is reachable.
- **A source call graph**, with `golang.org/x/tools`. Its best case is precision
  about the source. It describes the source, not the binary that ships, needs a
  whole-program analysis, and cannot read a prebuilt binary at all.
- **Source scanners for cryptography**, such as sonar-cryptography or cdxgen
  `--include-crypto`. Their best case is coverage of call sites. The first needs
  a SonarQube server and a JVM and lists cryptography a binary cannot run; the
  second covers JavaScript, TypeScript and Java, not Go.
- **A failure for an archive's vulnerabilities too**, each accepted by a
  statement that names the archive's version. Its best case is that a person has
  judged each one. Every new version would need dozens of statements with
  nothing to decide, and those would be signed unread.
- **An exceptions list without expiry.** Its best case is simplicity. Entries
  outlive their reasons, and the list becomes a place where findings go to be
  forgotten.

## Costs

- **The linker over-keeps a little.** Some methods are kept that a program does
  not call, and Go's FIPS 140-3 module links a self-test of each of its
  algorithms, so a CBOM can list more than runs, and govulncheck can report a
  vulnerability reachable through a path no input takes.
- **A vulnerability in an archive can stay unnoticed.** The check passes with
  it, and the list is in the check's receipt, which few people open when it
  passes.
- **Run-time choices have no symbol.** An AES key's size, the hash an HMAC uses
  and the cipher suites TLS negotiates are decided when it runs; the CBOM names
  the algorithm without them.
- **A table kept by hand.** The CBOM maps the packages, types and generic
  instantiations of Go's `crypto` packages, and of the other modules that
  implement cryptography, to what they implement. A package of one of those
  modules that no rule classifies fails the CBOM, and a test fails when a Go
  release adds one, so the table cannot fall silently behind.

## Evidence

- A vulnerable function in a required module that no code of the workspace calls
  is not reported, because govulncheck reads what the code reaches, not what
  `go.mod` lists.
- A generic instantiation names its type arguments, so the CBOM tells ECDSA over
  P-256 from ECDSA over P-384, which no package-level scan can.

## Revisit when

- A tool reads reachability for the other ecosystems the images hold; the
  package-matching scan would then give way to it.
- Go records run-time cryptographic choices, such as in a FIPS mode's service
  indicators, that a binary reader could include.
