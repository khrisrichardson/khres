<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 25. A module hears from another through its setting

## Context

A check sometimes has to leave out what another tool handles. kustomize-validate
builds each root kustomization of a workspace, but a Talos fleet's
kustomizations hold Talos documents, which kustomize alone can't build. Only
Talos's module can tell which those are, since it reads their documents.

The two modules point one way: Talos builds on kustomize. When kustomize's check
learned of the fleets by importing Talos's package, a part depended on its own
consumer, and every workspace that checks its kustomizations built Talos's
libraries to do it. The plan of what a change affects has to know the same
thing, or it names checks that don't exist.

## Decision

A module that needs what another module finds takes it as a setting in
`dagger.toml`, and the module that finds it writes the setting.

- **The setting is Dagger's own.** kustomize-validate has one optional
  constructor argument, `builtElsewhere`, a list of directories, which Dagger
  reads from `[modules.<name>.settings]`. `roots/build` and `basePatches` leave
  out each root kustomization at or under one. A workspace without another such
  tool sets nothing.
- **A generator writes the whole list.** `talos-transform/built-elsewhere` finds
  the workspace's fleets and writes them, so nobody lists them by hand. It owns
  the key: an entry written by hand is out of date to it, and it removes the
  setting when there is no fleet.
- **The module is found by its source.** A workspace names a module as it likes,
  so the generator looks for kustomize-validate by the end of its source, local
  or pinned. It writes to each one it finds, and nothing when there is none.
- **The plan reads the same setting.** `kustomize:built-elsewhere`, which the
  root kustomizations exclude, is what `dagger.toml` says, so a change to the
  setting alone affects the checks it changes.
- **No setting fails loudly.** A fleet with none fails: `roots/build` finds that
  its node doesn't build, and `basePatches` could not run.
- **An entry leaves out no more than it must, and says what it leaves out.** The
  generator names each fleet's root, but for a fleet at the workspace's root it
  names each node, since `.` would leave out every kustomization. Each check
  prints which roots each entry leaves out, and refuses an entry that leaves out
  none.

## Alternatives

- **Importing the module that knows.** Its best case is no setting and nothing
  to keep up to date. A part then depends on its consumer, and each workspace
  builds the libraries of tools it doesn't use.
- **The consumer's module calling the check**, as talos-validate calling
  kustomize-validate with its fleets. Its best case is no setting. It puts
  kustomize's judgement under Talos, and a workspace has to run one of two
  modules and skip the other.
- **A module generated in each workspace to pass the list.** Its best case is
  that no module's setting is written by another. It is a whole module, with its
  own dependencies, to carry one list.
- **Reading a failed build as another tool's.** Its best case is that nothing is
  declared at all. kustomize's "missing Resource metadata" is also what a broken
  Kubernetes manifest gives, so the check would pass over real failures.

## Costs

- **A workspace with fleets runs the generator before its checks pass**, once
  when it adopts this and again whenever a fleet moves. The stale check says so.
- **One module writes in another's table of `dagger.toml`.** Its declaration
  names the one key, so `reconcile/conflicts` fails when a second generator
  claims it.
- **One contributor.** The generator owns the whole list, so a second tool's
  entries have no place in it.

## Evidence

- `modules/siderolabs/talos/cmd/transform/elsewhere.go`: the generator, with the
  one key it owns.
- `modules/kubernetes-sigs/kustomize/pkg/kustomization/elsewhere.go`: how the
  module is found, and the setting the plan and the check read.
- With no setting, on a workspace with one ordinary kustomization and one fleet
  node, `roots/build` fails at the node with "missing Resource metadata", and
  with it, builds the ordinary one alone.

## Revisit when

- A second tool has kustomizations to leave out, so the list needs an owner for
  each part.
- Dagger lets a module read what another contributes, with no value written in
  between.
