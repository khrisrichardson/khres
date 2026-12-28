<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 16. The engine, the library and the admission bar

## Context

This repository holds three kinds of code. One plans and runs checks and
generators: it finds what a change affects, who owns each path, and runs
generators to a fixed point. One is the Dagger modules that wrap tools and check
or generate one kind of file each. One is the set of checks a repository adopts
to hold itself to the modules' conventions. Any repository should be able to use
each kind without taking the others' assumptions, and without this repository's
own data or policy coming along.

Code that mixes these kinds can't be reused apart. A planner that imports a
module's package needs that module to run. A model of ownership written against
a framework's types can only be tested with that framework running, and has to
change when the framework does.

## Decision

The code is three layers, and each depends only on the layers below it.

- **The engine.** It plans and runs checks and generators.
  - **It depends on no module of this workspace.** A depguard rule denies the
    engine every module's packages but its own (#108, #451). depguard sees only
    direct imports, and that is enough: what the engine imports is its own code
    or a third-party package, and no third-party package imports a module of
    this workspace.
  - **It finds modules by discovery and registration.** It reads `dagger.toml`
    and the repository's `go.mod` files, never a path layout (#110). A module
    registers what the engine needs from it, such as the kinds of file it owns,
    so the engine holds no list of them (#109). A language's concepts are its
    toolchain's, even where the engine uses one: Go's files, its modules and
    where its code lies are Go's module package's, and a depguard rule keeps Go
    module discovery out of the engine (#417).
  - **Its model has no framework in it.** What a change affects, who owns which
    path, and the fixed point of generators are plain Go in packages that import
    no Dagger SDK. Thin adapters translate between them and Dagger. A depguard
    rule denies those packages the SDK and the generated clients, and leaves out
    only the adapters (#158).
  - **It is its own Go module**, `modules/khrisrichardson/khres/engine` (#146),
    and holds only what planning and running use. What reads Dagger's own files,
    names and values is Dagger's library, `modules/dagger/dagger/pkg`.
- **The library.** Dagger modules any repository can import, each owning one
  subject. A module that wraps a tool lives under the project that publishes the
  tool, `modules/<owner>/<project>/`; a concept this repository owns lives under
  its own project, `modules/khrisrichardson/khres/pkg`, as the citation grammar
  `reference` and the forge model `forge` do. How a check ended,
  `modules/khrisrichardson/khres/outcome`, is a Go module of its own, since
  almost every check imports it and would otherwise take on what the other
  concepts require. A module holds no consumer's data or policy (#148). It may
  use the engine; the engine never uses it.
- **The admission bar.** The checks a repository adopts, in
  `modules/khrisrichardson/khres/pkg/checks`. Each proves it can fail (the
  decision
  [a check proves it ran and that it can fail](0017-a-check-proves-it-ran-and-can-fail.md)).
  The bar may use the library and the engine; neither uses it.

A part names what it rests on, never what rests on it: no engine or library code
names a consumer's path (#111). A depguard rule per directory holds each layer
to the ones below it: the engine, `outcome`, `reference`, `forge` and `checks`
each have one, so an import upward fails lint.

## Alternatives

- **One layer**, every package free to import any other. Its best case is the
  least code to move. No part can be used without the rest, and a consumer takes
  this repository's policy along with its modules.
- **Two layers, engine and modules**, with the checks a repository adopts as
  ordinary modules. Its best case is one fewer boundary. A repository could not
  adopt the conventions without adopting every module, and the checks that hold
  the modules to the bar would sit beside what they judge.
- **The model in Dagger's types.** Its best case is no adapter code. The model
  could only be tested with an engine running, and every SDK change would reach
  it.

## Costs

- **Adapters.** Each engine package with Dagger at its edge splits into a model
  package and an adapter.
- **Registration.** A module that owns a kind of file declares it, instead of
  the engine listing it.
- **Inversion first.** What the engine needs from a module, the module
  registers, or a consumer composes; the rule allows no shortcut while that is
  built.

## Evidence

- `.golangci.yml`, depguard's `engine` rule: the deny of every module's
  packages, and the one allow, the engine's own.
- `.golangci.yml`, depguard's `model` rule: the deny of the Dagger SDK and the
  generated clients, and each package left out, an adapter.
- `.golangci.yml`, depguard's `go-modules` rule: the deny of Go's go.mod parser,
  and the one file left out, the reader of declarations.
- [depguard](https://github.com/OpenPeeDeeP/depguard): in lax mode, a longer
  allow beats a deny, so a dependency stays out unless allowed by name.

## Revisit when

- Dagger provides a model of checks and generators that a non-Dagger engine can
  run, so the engine's model could rest on it.
