# 5. Generated, discovered or checked, not merely conventional

## Context

A workspace of modules is consistent only where something holds it so. Every
module, list and table written by hand is a place where two things that should
agree can stop agreeing, and the failure is silent: a module left out of a list
is simply not checked, a README row nobody updates still reads as true, and two
modules that each wrap a tool differently each work.

## Decision

Every fact in the workspace is one of three things.

- **Generated** from its source, and validated by running the generator: its
  stale check fails when the committed copy no longer matches, and CI's
  reconcile fails on any generated file that does not
  ([a change runs what it reaches](0009-a-change-runs-what-it-reaches.md)). A
  formatter is a generator, and has no separate check that runs the same tool in
  check mode. A separate check exists only for findings no generator can fix,
  such as golangci-lint's.
- **Discovered** from the layout and the code, not listed. The modules and their
  clients in `dagger.toml` are found from each `dagger-module.toml` and the
  code's imports.
- **Checked**, where it can be neither: a convention the discovery depends on is
  enforced by a check, so it is load-bearing and visible.

Modules come in kinds, and a kind is a contract, not a habit. A module's kind
follows from what it is and what it declares, never from its name: one whose
main object has a `Ctr`, or whose `New` takes a source, wraps a tool; one with a
`Service` method runs a server; and a function marked `+check` or `+generate`
holds to the contract of a check or a generator, whichever module declares it. A
pin transformer's `cmd/transform` holds a KRM function, no Dagger module. The
[modules README](../../modules/README.md#contracts) gives each kind's contract.

The `daggerkind` linter, built into golangci-lint, reads each module's
type-checked code for the contract of its kind, and `dagger-validate/readmes`
holds each module that declares a check, a generator or a service to a README
with a generated section. `dagger-generate/toolchains` writes toolchains from a
`toolchain.yaml`; a module written by hand meets the same contract, and the same
checks hold both.

## Alternatives

- **Lists and conventions kept by hand**, with review to catch drift. Their best
  case is a small workspace whose few owners remember every convention. The cost
  grows with each module, and review catches an omission only when someone
  thinks to look for it.
- **One scaffold for every module.** Its best case is a fleet of near-identical
  modules. Here the kinds differ in kind: a generated scaffold for a validate
  module would be a template around the one function that is the module, so the
  contract is checked instead.
- **A validate module beside every generator**, such as a `taplo-validate` that
  runs `taplo fmt --check`. Its best case is a check that runs faster than the
  generator. The cost is each formatter's rules in two places, which can
  disagree.

## Costs

- **Conventions become load-bearing.** A directory in the wrong place is a
  module the workspace does not find, or a check that fails, so a contributor
  must learn the layout before adding to it. The checks' messages say what they
  expected.
- **Generators feed each other**, so one edit can run several in turn, and each
  declares what it reads and writes, a statement beside its code that must stay
  true for a reconcile to run the right ones
  ([a change runs what it reaches](0009-a-change-runs-what-it-reaches.md)).
- **Generators that read the network** have no stale check: their output changes
  with nothing changed here. They run weekly, by `upgrade.yaml`, or when someone
  chooses to move what they resolve, so between runs the workspace may lag what
  they would write.

## Evidence

- Adding a toolchain is writing its `toolchain.yaml`: its module and its
  `dagger.toml` entry are generated, and the same checks hold it as hold every
  other.
- `daggerkind`'s fixtures are modules that break each clause, and it reports
  each at the declaration that breaks it.
- Where a library does the job, a function calls it in process rather than
  running a CLI, so there is one less module to fit a contract: the image
  transformer uses go-containerregistry, with no crane module, and `dagger.toml`
  is written through Dagger's own `Workspace` API.

## Revisit when

- A kind gains enough members that are near-identical for a generated scaffold
  to remove code rather than move it, as Tool modules did.
- A convention needs an exception. An exception declared and checked in one
  place keeps the rule; an exception by habit ends it.
