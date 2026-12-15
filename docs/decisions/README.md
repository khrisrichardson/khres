# Decisions

The decisions that shape this workspace, each with what it was weighed against
and what follows from it. Every record here is in force. Each has the same
sections: Context, Decision, Alternatives, Costs, Evidence, and Revisit when,
which names what would reopen it. A decision that is replaced keeps its record,
marked at its top with the one that replaced it.

<!-- BEGIN decisions -->

- [1. The build is Dagger modules](0001-the-build-is-dagger-modules.md)
- [2. Pins are setters, bound by name](0002-pins-are-setters-bound-by-name.md)
- [3. Concurrency is bounded once, at the engine](0003-concurrency-is-bounded-once-at-the-engine.md)
- [4. Every input is content-addressed and committed](0004-every-input-is-content-addressed.md)
- [5. Generated, discovered or checked, not merely conventional](0005-generated-discovered-or-checked.md)
- [6. Judge the binary that ships, not the dependencies it declares](0006-judge-the-binary-that-ships.md)
- [7. Verify signatures as the node verifies them](0007-verify-as-the-node-verifies.md)
- [8. Boot the clusters inside Dagger, as a check](0008-boot-the-cluster-inside-dagger.md)
- [9. Upgrades move only the edges chosen](0009-upgrades-move-only-the-edges-chosen.md)
- [10. Reproducible builds, attested by a workflow that runs none of them](0010-reproducible-and-attested-by-an-isolated-workflow.md)
- [11. A change runs what it reaches](0011-a-change-runs-what-it-reaches.md)
- [12. The Go SDK comes from a fork that mounts Go caches](0012-the-go-sdk-from-a-fork-with-go-caches.md)
- [13. A check holds what it reads](0013-a-check-holds-what-it-reads.md)
- [14. Releases are cut weekly, from the commits](0014-releases-are-cut-weekly-from-the-commits.md)
- [15. A library builds with both supported Go releases](0015-a-library-builds-with-the-two-supported-go-releases.md)
- [16. An incompatible change is a breaking release](0016-an-incompatible-change-is-a-breaking-release.md)
- [17. Repositories couple only through pins](0017-repositories-couple-only-through-pins.md)
- [18. The engine, the library and the admission bar](0018-engine-library-and-bar.md)
- [19. A check proves it ran and that it can fail](0019-a-check-proves-it-ran-and-can-fail.md)
- [20. A decision is a check, a doc or a record](0020-a-decision-is-a-check-a-doc-or-a-record.md)
- [21. A reference is stamped by what it cites](0021-a-reference-is-stamped-by-what-it-cites.md)
- [22. Names are whole words from established sources](0022-names-are-whole-words-from-established-sources.md)
- [23. CI logic is Go behind a forge port](0023-ci-logic-is-go-behind-a-forge-port.md)
- [24. A library module meets the bar it ships](0024-a-library-module-meets-the-bar-it-ships.md)
- [25. Every path has one storage class](0025-every-path-has-one-storage-class.md)
- [26. Apache-2.0, with a DCO sign-off on every commit](0026-apache-2-with-a-dco-sign-off.md)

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
