<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Glossary

One word for each concept, used the same way in code, templates, docs and
decision records. Where this repository's code still uses an older word, the
**Instead of** column names it, and an issue under
[#137](https://github.com/khrisrichardson/khres/issues/137) renames it.

## How a word is chosen

- **Established, and faithful.** Each word comes from a tool or field that
  already has the concept: Dagger, Go, Make, git, Kubernetes, kpt, kustomize, or
  another. A borrowed word means what it means at its source, and the code
  behaves as that source's concept does.
- **When sources collide, the longest-lived wins.** Where two faithful sources
  name one concept differently, the word comes from the one in continuous use
  the longest, unless a reason recorded here says otherwise.
- **A shared word is qualified, never replaced.** Where two sources use one word
  for different things (module, workspace, generate), each use names its owner:
  "Dagger module", "Go module". The word alone may mean one of them where the
  terms below say which.
- **A new word only for a new concept.** A coined word is argued for here, and
  given up once an established one turns up.
- **Whole words.** Names are whole words in a hierarchy that reflects the
  domain, as Go's `encoding/json` does. Initialisms Go defines (`HTTP`, `ID`),
  terms of art (`SBOM`) and names an upstream defines keep their form. So does
  `ws`, the name Dagger's documentation gives a `Workspace` argument. The CLI
  has a `--workspace` flag of its own, so `dagger call` stops at an argument
  named `workspace` once anything follows the function's name.

## The layers

Dependencies point one way: a consumer depends on the library, and the library
on the engine. Neither the engine nor the library names a consumer's layout,
content or policy.

| Term              | Meaning                                                                                                                                                                                                                   |
| :---------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **engine**        | Plans which checks and generators a change affects, and runs generators until nothing changes. Its Dagger module is `reconcile`.                                                                                          |
| **library**       | The Dagger modules any repository can import, each wrapping a tool or owning a concept. A tool's module lives under `modules/<owner>/<project>/`; a concept this repository owns, under `modules/khrisrichardson/khres/`. |
| **admission bar** | The checks a repository adopts to hold itself to these conventions. Each is proven by a positive and a negative control.                                                                                                  |
| **consumer**      | Any repository that uses the library. What only a consumer has (its clusters, its layout, which images it publishes, which workflow runs which check) stays in the consumer.                                              |

## Terms

| Term                                | Meaning                                                                                                                                                                                     | Source                                                       | Instead of             |
| :---------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | :----------------------------------------------------------- | :--------------------- |
| **affected**                        | A check or generator a change selects. Each affected one has a **reason**.                                                                                                                  | Dagger's `--since`                                           |                        |
| **base**                            | The commit a change is compared with.                                                                                                                                                       | Dagger's `--since`, git                                      |                        |
| **check**                           | A Dagger function marked `+check`. It passes or fails, and changes nothing.                                                                                                                 | Dagger; GNU `make check`                                     |                        |
| **clean**                           | The outcome of a check that executed successfully, examined at least one input and found nothing. The only outcome that passes.                                                             | decision 0017                                                |                        |
| **collection**, **keys**, **items** | A Dagger object whose items are found by its keys, such as one item per Go module.                                                                                                          | Dagger                                                       | members                |
| **conflict**                        | Two managers declaring the same part. It is an error, found before anything runs, and never settled by one taking over.                                                                     | Kubernetes Server-Side Apply                                 | claim                  |
| **could not run**                   | The outcome of a check whose run proves nothing: its tool failed or names no version, or it examined nothing. It blocks, as findings do, and is never a skip.                               | decision 0017                                                | skipped                |
| **Dagger module**                   | A module Dagger loads, declared in `dagger.toml`. Always qualified.                                                                                                                         | Dagger                                                       | project                |
| **Dagger workspace**                | Dagger's `Workspace`: the files a Dagger call sees. "Workspace" alone means this.                                                                                                           | Dagger                                                       |                        |
| **delta**                           | What changed between two versions.                                                                                                                                                          | SCCS (1972)                                                  |                        |
| **diff**                            | What a generator returns: the difference between the files as they are and as it would write them, **applied** or **discarded**. Dagger's type for it, `Changeset`, keeps its name in code. | diff (1974); git                                             | changeset, patch       |
| **findings**                        | The outcome of a check that executed successfully and reported results. It blocks.                                                                                                          | decision 0017; SARIF 2.1.0's `results`                       |                        |
| **generated file**                  | A file a generator writes in full. Marked `linguist-generated` in a `.gitattributes`, and, where its format has comments, headed with Go's `// Code generated … DO NOT EDIT.` line.         | GitHub Linguist; Go                                          | managed-by, written-by |
| **generator**                       | A Dagger function marked `+generate`, which returns a diff. `go generate` is always called that.                                                                                            | Dagger; yacc (1975)                                          |                        |
| **Go module**                       | A module Go builds, with its `go.mod`. "Module" alone means this.                                                                                                                           | Go                                                           |                        |
| **Go workspace**                    | A set of Go modules built together through `go.work`. Always qualified.                                                                                                                     | Go                                                           | workspace              |
| **inputs**, **outputs**             | What a generator or check declares it reads and writes. A change to an input affects it.                                                                                                    | Make (1976), Bazel, Nix                                      | reads, writes, watches |
| **invocation**                      | One run of a tool: the tool and its version, whether it executed successfully, what it examined, and its results. In code, a SARIF run with one invocation.                                 | SARIF 2.1.0's `invocation`                                   |                        |
| **KRM function**                    | A program that reads and writes Kubernetes resources, run by kpt or kustomize. Its role (generator, transformer, validator) comes from how it is wired, never from its name.                | kpt, kustomize                                               | pin transformer        |
| **manager**, **owns**, **part**     | A generator is a manager; it owns the parts it declares as outputs. A part is a whole file, a YAML field, or a delimited region of any other file.                                          | Kubernetes Server-Side Apply                                 | owner, claims          |
| **minimum release age**             | How long a release must have been out before an upgrade moves to it.                                                                                                                        | Renovate                                                     | release-age floor      |
| **minimum version**                 | The lowest version that fixes a finding.                                                                                                                                                    | Go's minimal version selection                               | fix floor              |
| **negative control**                | An input a check must pass, proving it does not flag what it shouldn't.                                                                                                                     | laboratory practice                                          |                        |
| **outcome**                         | How a check ended: clean, findings or could not run, decided from its invocation alone.                                                                                                     | decision 0017                                                |                        |
| **path filters**                    | The paths whose change starts a CI workflow.                                                                                                                                                | GitHub Actions' `on.<event>.paths`                           | triggers               |
| **pin**                             | A value fixed to an exact version or digest, with a **pin marker**: a comment naming where the value comes from, so a tool can move it.                                                     | apt pinning                                                  | setter                 |
| **planned**                         | Computed without running anything.                                                                                                                                                          | Dagger                                                       |                        |
| **positive control**                | An input a check must flag, proving it can fail.                                                                                                                                            | laboratory practice                                          | known positive         |
| **receipt**                         | What a check records of what it ran, its invocation, from which its outcome follows.                                                                                                        | decision 0017                                                |                        |
| **reconcile**                       | Run generators until nothing changes, converging on what the declarations describe.                                                                                                         | CFEngine's convergence (1993); Kubernetes' reconciler (2014) |                        |
| **repository**                      | The git repository a consumer keeps its code in: its history, commits and remotes, and what is published from it. A Dagger call sees its files as the workspace.                            | git                                                          |                        |
| **required version**                | The version of a dependency a Go module requires.                                                                                                                                           | Go                                                           | held version           |
| **self-signed certificate**         | A certificate signed by its own key, trusted only by a client handed it directly. The `selfsigned` package names it in one word.                                                            | RFC 5280                                                     |                        |
| **staleness check**, **up to date** | The check Dagger derives from each generator. It passes when applying the generator's diff would change nothing.                                                                            | Dagger                                                       | stale check            |
| **stand-in**                        | A pattern that stands for files found by reading other files, such as the images a kustomization references.                                                                                | coined, below                                                |                        |
| **tool module**                     | A library module that wraps one tool, such as a CLI, at a pinned version. `generate tool` writes one, and records how in its `tool.yaml`.                                                   | Go's `tool` directive                                        | toolchain              |

## Words not used

- **Kind**, for a module's role: it collides with Kubernetes' `kind`. A Dagger
  module's roles are what it declares: `+check`, `+generate`, or a service.
- **Toolchain**, for a library module: in Go and GNU usage a toolchain is a
  language's compiler and tools. A module that wraps a tool is a tool module.
- **Project**, for a group of modules: grouping by upstream repository is one
  consumer's layout. The units are the Dagger module and the Go module.
- **Member**, for a collection's item: Dagger uses it only for the roles of a
  collection's functions.
- **Harness**, for the engine: the word already names other things in testing.
- **Changeset**, for what a generator returns: git's glossary calls it
  "BitKeeper/cvsps speak for 'commit'", something recorded, while a diff is
  applied or discarded. Dagger's `Changeset` type keeps its name in code.
- **Patch**, for the same: here a patch is a Kubernetes, kustomize or Talos
  patch.
- **Gate** and **train** are words a consumer may use for its own process; the
  library does not.

## Ownership: where Server-Side Apply's words fit, and where they don't

The engine takes its ownership words from Kubernetes Server-Side Apply, and
departs from it in four ways:

1. **A part is more than a field.** In YAML a part is a field. In other files it
   is a whole file or a delimited region, such as a block in Markdown.
2. **No taking over.** Server-Side Apply lets a manager force a change and take
   ownership. Here a conflict is always an error.
3. **One manager may be lowest priority.** A formatter's layout yields to every
   other manager's content. Server-Side Apply has no priority between managers.
4. **Ownership is declared, not recorded.** Server-Side Apply records owners in
   `managedFields` when it applies a change. The engine keeps no record: each
   generator declares its outputs in code versioned with the repository, the
   engine checks the declarations against each other before anything runs, and
   checks each run's diff against them after. Ownership never moves because
   something was written; it moves only when two declarations change.

Talos's COSI, whose controllers declare their outputs up front, is the precedent
for declaring rather than recording.

## Stand-in

No established word names "a pattern that stands for files found by reading
other files". Include patterns, globs and Make's prerequisites all name files
directly. A stand-in is resolved by reading: a kustomization names the files it
references, a Go package names what it embeds. The engine resolves each stand-in
to the files it stands for before planning, so a change to one of those files
affects whatever declared the stand-in as an input. The word gives way to an
established one if one turns up.
