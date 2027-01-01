<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Decisions

The decisions that shape this workspace, each with what it was weighed against
and what follows from it. Every record here is in force. Each has the same
sections: Context, Decision, Alternatives, Costs, Evidence, and Revisit when,
which names what would reopen it. A changed decision is rewritten in place, its
commit naming why and the issue that decided it, and a record is cited by its
name, never its number. A record states the design as decided. Where nothing
holds a part of it, it says "not yet" beside that part, with the issue that
tracks it.

<!-- BEGIN decisions -->

- [1. The build is Dagger modules](0001-the-build-is-dagger-modules.md)
- [2. Pins are setters, bound by name](0002-pins-are-setters-bound-by-name.md)
- [3. Concurrency is bounded once, at the engine](0003-concurrency-is-bounded-once-at-the-engine.md)
- [4. Every input is content-addressed and committed](0004-every-input-is-content-addressed.md)
- [5. Generated, discovered or checked, not merely conventional](0005-generated-discovered-or-checked.md)
- [6. Judge the binary that ships, not the dependencies it declares](0006-judge-the-binary-that-ships.md)
- [7. Upgrades move only the edges chosen](0007-upgrades-move-only-the-edges-chosen.md)
- [8. Reproducible builds, attested by a workflow that runs none of them](0008-reproducible-and-attested-by-an-isolated-workflow.md)
- [9. A change runs what it affects](0009-a-change-runs-what-it-affects.md)
- [10. The Go SDK comes from a fork that mounts Go caches](0010-the-go-sdk-from-a-fork-with-go-caches.md)
- [11. A check holds what it reads](0011-a-check-holds-what-it-reads.md)
- [12. Releases are cut weekly, from the commits](0012-releases-are-cut-weekly-from-the-commits.md)
- [13. A library names the oldest Go its dependencies allow](0013-a-library-names-the-oldest-go-its-dependencies-allow.md)
- [14. An incompatible change is a breaking release](0014-an-incompatible-change-is-a-breaking-release.md)
- [15. Repositories couple only through pins](0015-repositories-couple-only-through-pins.md)
- [16. The engine, the library and the admission bar](0016-engine-library-and-bar.md)
- [17. A check proves it ran and that it can fail](0017-a-check-proves-it-ran-and-can-fail.md)
- [18. A decision is a check, a doc or a record](0018-a-decision-is-a-check-a-doc-or-a-record.md)
- [19. A reference is stamped by what it cites](0019-a-reference-is-stamped-by-what-it-cites.md)
- [20. Names are whole words from established sources](0020-names-are-whole-words-from-established-sources.md)
- [21. CI logic is Go behind a forge port](0021-ci-logic-is-go-behind-a-forge-port.md)
- [22. A library module meets the bar it ships](0022-a-library-module-meets-the-bar-it-ships.md)
- [23. Every path has one storage class](0023-every-path-has-one-storage-class.md)
- [24. Apache-2.0, with a DCO sign-off on every commit](0024-apache-2-with-a-dco-sign-off.md)
- [25. A module hears from another through its setting](0025-a-module-hears-from-another-through-its-setting.md)

<!-- END decisions -->

## Declined

Proposals weighed and declined without a record of their own, each with why and
what would reopen it, so a declined idea comes back only with something new. An
option a record weighed is in that record's Alternatives.

- **A coverage percentage gate.** Tests that cannot fail satisfy it.
  [Mutation testing](https://github.com/khrisrichardson/khres/issues/161)
  measures what coverage only stands in for. Reopen if mutation testing proves
  too slow to run on each change.
- **Issue templates.** Issues here are written to one shape already, a problem,
  the gate that holds it and its controls, which a template's fields would
  contradict. Reopen when issues from outside show what a template should ask.
- **Retracting published state with tombstones.** Generators already delete the
  files their declarations no longer call for, and published images are
  immutable by digest. Reopen if the library publishes state that can be
  withdrawn.
- **Priority labels.** What to work on next follows from the issues' "blocked
  by" links: the open issues nothing blocks, ranked by how many they unblock.
  Reopen if two unblocked issues compete and the graph cannot order them.
