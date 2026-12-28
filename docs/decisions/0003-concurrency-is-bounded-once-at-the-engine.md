<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 3. Concurrency is bounded once, at the engine

## Context

Most checks run one step in every Go module of the workspace: test, lint, scan,
format. Run one module at a time, a check takes the sum of its modules; run all
at once, it can ask for more containers than the machine has CPUs, and
`dagger check` runs every check at once on top of that. Each check limiting
itself, the usual answer, composes badly: forty checks each allowed eight
containers is three hundred and twenty, and a limit low enough to be safe when
every check runs starves a check that runs alone.

## Decision

The engine is the one bound. It runs with `--oci-max-parallelism num-cpu`, so it
runs at most as many containers at once as the machine has CPUs, and queues the
rest, across every check of a run. `module.Each` and `module.EachChange`, which
Go's module package gives a check or generator to run a step in each Go module,
start every module's step at once and bound nothing themselves; test and lint
instead run each Go module as a check of its own, under the same bound. They
also report every module's failure, each prefixed with its module, sorted, not
just the first.

## Alternatives

- **A bound in each check**, such as a semaphore in `module.Each`. Its best case
  is a check that behaves the same on every engine. Under the engine's bound it
  leaves CPUs idle: a check walking its modules a few at a time waits on its own
  limit while the engine has capacity.
- **One module at a time.** Its best case is readable output and the least
  memory. A check's time is then the sum of its modules'.
- **No bound at all.** Its best case is nothing to configure. The engine then
  starts every container at once and the machine thrashes.

## Costs

- **The bound lives in engine configuration**, outside the modules, so a run is
  bounded only where the engine is started with it. An engine started with
  Dagger's defaults applies its own default instead.
- **Memory is not bounded.** The engine limits containers by CPU count, not by
  memory, so a run of many memory-hungry steps can still exhaust it.
- **Output interleaves.** Failures are collected and sorted, but progress output
  from many modules at once is harder to follow than one at a time.

## Evidence

- The doc comment of `module.Each` names the engine's flag as the bound, so a
  contributor writing a check finds the bound where they would add one.

## Revisit when

- Dagger bounds by memory as well as CPU, or schedules by cost; the engine's
  bound should then be that.
- Checks move to an engine that cannot be configured, such as a hosted one; a
  bound would then belong in the library again, chosen for that engine.
