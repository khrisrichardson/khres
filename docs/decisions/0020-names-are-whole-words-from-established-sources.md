<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 20. Names are whole words from established sources

## Context

This repository borrows its concepts from tools that already have them: Dagger,
Go, git, Kubernetes, kpt, kustomize and others. Each tool names its concepts,
and two tools sometimes name one concept differently, or one word differently. A
name invented here, or one that runs words together, has to be learned and
explained. A word that means one thing in one file and another thing elsewhere
misleads whoever reads both.

Go's own style asks for short package names, lower case, with no underscores,
and says nothing about running words together. Its standard library nests
packages into a hierarchy instead, as `encoding/json` does.

## Decision

- **Whole words in a hierarchy.** Each package path element is a whole word, and
  the hierarchy carries the domain, as `encoding/json` does. A name that runs
  words together, such as `pintransformers`, becomes `pin/transformers`. The
  `naming` linter, a golangci-lint module plugin, checks each element against
  the words the package itself uses, and suggests the split.
- **No names that say nothing.** `util`, `common`, `misc` and their kin are
  refused, since they name no subject.
- **A length limit.** A path element or identifier longer than 80 characters is
  refused: a title belongs in a file's content, not its name.
- **Exceptions carry a reason.** A repository adds a term only with a reason
  that starts `upstream:`, `initialism:`, `convention:` or `domain:`. Go's
  initialisms (`HTTP`, `ID`), terms of art (`SBOM`) and names an upstream
  defines keep their form.
- **Established words, used faithfully.** A concept takes the word of a tool or
  field that already has it, and means what it means at its source. Where two
  faithful sources collide, the one in continuous use the longest wins. A word
  two sources use for different things is qualified, as "Dagger module" and "Go
  module" are, never replaced. A new word is coined only for a new concept.
- **One meaning per word.** `docs/glossary.md` defines each term once, and a
  check refuses a second definition (not yet: #190).
- **Renames go one concept at a time** (#137), across code, templates and docs
  together.

## Alternatives

- **Go's rule alone**: short, lower case, no underscores. Its best case is the
  shortest names. It allows run-together names, which a reader has to split to
  understand.
- **A dictionary of allowed words.** Its best case is a check that knows
  English. It refuses every term of art and upstream name until listed, and the
  list grows without bound. The words a package already uses in its own comments
  and identifiers are a dictionary that needs no upkeep.
- **Coined names for this repository's concepts.** Their best case is a name
  that fits exactly. Each one is a word every reader has to learn, for a concept
  another tool has already named.
- **The newest source's word when sources collide.** Its best case is current
  vocabulary. It changes as fashions do, while the longest-lived word is the one
  most readers already know.

## Costs

- **Longer import paths.** Two short elements replace one run-together name.
- **Renames break consumers.** Each rename of a library path or Dagger name is a
  breaking change under the decision
  [an incompatible change is a breaking release](0014-an-incompatible-change-is-a-breaking-release.md).
  Grouping them in one release limits the count.
- **A glossary to keep.** A new concept needs an entry before its word is used.

## Evidence

- `modules/golangci/golangci-lint/cmd/golangci-lint/linters/naming`: the linter,
  with its positive and negative cases.
- `docs/glossary.md`: the terms, and how a word is chosen.
- [Package names](https://go.dev/blog/package-names), the Go blog: short, lower
  case, and "avoid meaningless package names" such as util, common and misc.
- [Effective Go: package names](https://go.dev/doc/effective_go#package-names).

## Revisit when

- Go's style guidance takes a position on compound package names.
