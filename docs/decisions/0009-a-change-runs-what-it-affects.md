<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 9. A change runs what it affects

## Context

The workspace's generators feed each other. A tool module's record feeds its
module, the module feeds `dagger.toml`, `dagger.toml` feeds the Go SDK's code,
and the SDK's code feeds the module's own bindings generator. The pins feed the
Transformers derived from them, and everything feeds the READMEs' tables.
Several generators also write the same file: the pins and the engine's generator
each write setters in the same YAML, and the update generator and Talos's port
each write a `go.mod`, one its requirements and the other its held versions.

Dagger runs generators in parallel against the same workspace, so none sees
another's change from the same run. Which to run after a change, and in what
order, has to come from somewhere, and two generators writing one file must not
undo each other.

## Decision

Each check and generator declares what it reads and what it writes, in a
`declaration.Files` beside it, as a
[COSI](https://github.com/cosi-project/runtime) controller declares its inputs
and outputs. It reads the workspace only through that declaration, so what it
declares is all it can read; `daggerkind` holds it to that. It writes a file
whole, or a part of a file that others write too: the setters that name a
source, the values of chosen TOML keys, a `go.mod`'s requirements or its held
versions, a README's marked regions. Each part has one owner, as each field of a
Kubernetes object has one manager under
[server-side apply](https://kubernetes.io/docs/reference/using-api/server-side-apply/);
a formatter's claim, the layout, yields to every other. A floor owns no part: it
may only raise a value another owns, in the order the value's kind declares,
never lower it or choose it otherwise, as a minimum version bounds the version a
module's owner chooses. A kind with no order cannot be floored, and a value a
floor raises must have an owner.

The declarations are read from source, not run, so they are known before
anything is built. Two checks hold them:

- **Each run** of a generator is held to its declaration: a change to a file it
  does not write, or to a part of one that another owns, fails it, but for a
  floor's rise of a value another owns.
- **`reconcile/conflicts`** fails when two generators own the same of a file, or
  a floor bounds a value none owns, as the files stand, before any runs.

`reconcile dagger-workspace` runs what a change affects: the checkout's
uncommitted changes affect each generator that reads what they changed, or whose
code they changed, and what those write affects the next, until no generator
changes anything. The order follows from the declarations. A generator that
writes a file another reads, or is built from, runs first, so each runs once its
inputs have settled. Generators that read what each other write, as the update
generator and Talos's port do, run together until they settle; a formatter's
claim, which yields to every other, orders nothing. A change to the modules
finds their generators again, so a new module's generators run in the same
reconcile. A generator that fails, as one may on a workspace another has yet to
bring up to date, runs again when a change affects it, as a COSI controller is
queued again; the reconcile fails for one whose last run failed. One that reads
the network runs only when asked, as a weekly run asks, which leaves what it
moved in one pull request, or, when its `Files` say `OnChange`, when a change
affects it too: a change that moves a pin affects the pruning of the accepted
vulnerabilities. A reconcile runs each one at most once, so an upgrade and the
network generators its change affects never affect each other round.

An SDK's generator writes the code of many modules, each from that module and
its clients, so a change has it write the code of the modules the change
reaches: each it has a file of, each built from what it changes, and each that
has one of those as a client, however far. A change to a file that does not say
which modules it reaches, such as `dagger.toml` or a library's `go.mod`, has it
write the code of every module, and so does the nightly run.

A change affects a check the same way: `reconcile plan` lists the checks that
read what a pull request changed, or whose code it changed, and CI runs those,
with one reconcile from the pull request's base in place of a stale check per
generator. A push to main does the same from main's last commit that passed, so
it covers everything since, however many pushes came between and whether their
runs failed. A nightly run runs every check and every generator but those that
read the network, in both orders. An analysis another workflow already runs in
CI, such as `codeql`'s, which uploads what it finds to code scanning, is a
function to call locally, not a check, so no plan runs it twice and no list of
such checks lives in a module others pin.

## Alternatives

- **An order kept by hand**, a list of generators to run one after another. Its
  best case is a few generators whose order rarely changes. It runs everything
  each time, or relies on a reader to know which steps a change needs, and a new
  generator's place in it is a judgment someone has to make.
- **Running every generator until nothing changes**, with no declarations. Its
  best case is no declarations to keep. It runs every generator for any change,
  and it cannot tell a generator that undoes another's work from one that is
  merely slow to settle.
- **Declarations Dagger can see**, each returned by a function of the
  generator's module. Its best case is that they are found as functions are,
  with no name for a variable to keep. To read one, its module has to be built
  and run, and the plan would do that for every module before it knew which a
  change affects.
- **A build system of file targets**, as Make or Bazel declare. Its best case is
  a build in which each file has one rule that writes it whole. Here several
  generators write parts of one file, and a generator's output may change what
  another is built from, which a target graph cannot hold without a target per
  part.

## Costs

- **A declaration is a second statement** of what the code reads and writes. The
  checks hold it true where they can: a generator that writes beyond it, or
  reads beyond it, fails. One that reads less than it declares is only run more
  often than it needs.
- **Some reads are found, not declared.** What a Go package embeds, which its
  `//go:embed` lines name, what a kustomization builds from, which it names in
  turn, every file of a Go module, every file of a Talos fleet, the Omni cluster
  templates with the patches they name, the YAML files that hold a pin, the
  shell scripts a shebang marks, and the Go modules a pin transformer is built
  from, which its go.mod's replaces name, no pattern can list ahead of time. A
  declaration names a stand-in for them, and the run and the reconcile each find
  the files by reading those that name or mark them. Each such kind is a
  discovery the package that owns its format registers with the engine, so a new
  kind is a change to that package, not to the engine. The plan finds them at
  both ends of a change: a check is affected by a change to what it finds at
  either end, or when it finds something different, so a YAML file that is
  neither a cluster template nor holds a pin affects no check of either, though
  finding them reads every YAML file. When the files from before a change can't
  be read, as when it repairs a broken `dagger.toml`, every check they would
  decide is affected, and `reconcile affected` says why; those after it have to
  be readable. A generator is affected by any change to what its discoveries
  read to decide what they find, but not by one to the files a discovery reads
  only within what it finds: finding a pin transformer's embedded files reads
  every library module's Go sources, but only a change to the go.mod,
  Transformer API or function that makes a library module one, or to the modules
  it is built from, affects what builds them. A Go module's files stop where a
  Dagger module below it starts: a Dagger module is a Go module of its own,
  which nothing built from the module above reads, as a library module's Dagger
  module is none of what its pin transformer is built from.
- **Some reads are the workspace's to choose.** A setting of `dagger.toml` may
  give a module's constructor a file or directory, which no declaration of the
  module can name. The plan compares each module's settings at both ends of a
  change, and takes a path among them as read by every check of the module. A
  reconcile does the same for the module's generators, and no order follows from
  it: a generator that writes such a path may run after the one it is given to,
  which then runs again. Neither asks what a setting is for, so one that names a
  directory to leave out runs the module's checks and generators for a change
  there too. Each reads `dagger.toml` alone, not the settings that an
  environment or an include adds, and takes each path from the root of the
  workspace, as a run there does. Dagger takes one from the directory it is run
  in.
- **A declaration that misses a read passes a change it should have failed**, on
  a pull request and on main alike, since the plan never selects the check. The
  nightly run, which runs every check, shows it within a day.
- **Which fixed point a reconcile settles at can depend on order** when two
  generators read what each other write. The reconciler cannot rule that out;
  each generator's output depends on its sources alone, never on another
  generator's part of a file it reads, so there is one fixed point. A run with
  the order reversed settles at the same one when that holds. Of a generator
  that reads its own output, the reconcile can: it runs each that changed
  something once more at the end, and fails for one that changes it again. It
  leaves out those that read the network, whose sources may have changed.

## Evidence

- `reconcile dagger-workspace --all` runs every generator that does not read the
  network, each held to its declaration, and leaves a generated workspace
  unchanged.
- The reconciler's model test checks it against every schedule of every system
  of two generators over three files, and of random larger ones: it settles
  where every schedule settles, refuses a system only when generators are each
  built from what another of them writes whole, and reports a system that never
  settles only when one would go round for ever.
- `reconcile/conflicts` holds the pins and the engine's generator to different
  setters in the same files, and `dagger.toml`'s keys and layout to their
  owners.
- The ownership tests hold a floor to raising an owned value, and fail one that
  lowers a value, raises one no other output owns, adds or drops one, or changes
  what it does not claim.

## Revisit when

- Dagger runs generators to a fixed point itself, or orders them from what each
  declares, so the reconciler would be a second one.
- Generators come to read what each other write so often that the order a
  reconcile runs them in decides what the workspace holds.
