<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 1. The build is Dagger modules

## Context

This workspace builds, checks and keeps current a Go and Kubernetes repository
and the Talos clusters it describes. Its checks reach past a repository's files:
they boot a Talos cluster, verify image signatures against registries as a node
would, regenerate the workspace's own sources and fail when those drift, and run
against other repositories as well as this one. Each of those is code with tests
of its own, and the tools they drive are other people's CLIs, at versions pinned
here.

[kres](https://github.com/siderolabs/kres), Sidero Labs' project-scaffolding
tool, shares much of this ground. It renders a Makefile, a Dockerfile and CI
workflows into each repository from one `.kres.yaml`, and every target runs as a
stage of that Dockerfile under Docker Buildx, so a laptop and CI run the same
containers. A rendered repository needs nothing beyond `make` and Docker, every
step is a file a reader can open, and it keeps building when the renderer is
gone. Where the two meet, this workspace follows kres's conventions.

## Decision

The build is a Dagger workspace of small modules, each a Go program that runs
its tools in containers it builds from pinned inputs. A check is a function
marked `+check`, a generator one marked `+generate`. `dagger check` runs every
check, and CI runs the checks a change affects, one module's to a job. The same
modules serve this repository and any other.

What decided it is the shape of the checks above: each is a function with typed
inputs, written and tested in the same Go as the code it checks, which can call
the others, start services and read the results back, rather than a stage that
hands files to the next.

## Alternatives

- **A rendered Makefile and Dockerfile, as kres writes.** Its best case is a
  fleet of repositories that should build alike with nothing new on the host,
  and readers who expect a Makefile; it is proven across Sidero's repositories.
  For this workspace it would put the checks that boot clusters and call
  registries into shell inside Dockerfile stages, away from the Go and the tests
  the rest of the code has.
- **A Makefile or scripts, written by hand.** Their best case is a small
  repository with few tools, all of which its contributors already have. The
  cost is that each tool's version is whatever the host has.
- **Bazel or Nix**, hermetic by construction. Their best case is a large
  monorepo whose builds are the bottleneck. The cost is a build language every
  contributor must learn and every tool must be packaged for, for a workspace
  whose builds are small and whose tools are mostly other people's CLIs.

## Costs

- **The platform.** Dagger is the one tool the host needs, and the workspace
  depends on its engine, its SDK and its release cadence. The engine and CLI are
  pinned together, through `targetVersion` in `dagger.toml`, and an upgrade is
  that one edit. Dagger 1.0 is in beta, and its defects are this workspace's
  defects.
- **Opacity.** A reader cannot open a Makefile; the build is Go code, and what a
  check runs is in the module that defines it. `dagger functions` lists a
  module's checks and generators, each with the doc comment of the function that
  defines it.
- **Cold runs.** Everything runs in containers built from pinned inputs, so a
  first run on a new machine builds them all. Dagger's cache makes a repeated
  run redo only what a change invalidated. A CI runner starts with none of it,
  and keeps only the engine's cache volumes, Go's build caches among them, from
  main's last reconcile, each job those of the modules it uses, or its own where
  its checks fill them beyond the reconcile's. `dagger check` does not choose
  the checks a change affects
  ([dagger/dagger#15325](https://github.com/dagger/dagger/pull/15325)), so
  `reconcile plan` chooses them from what each declares it reads
  ([a change runs what it affects](0009-a-change-runs-what-it-affects.md)). A
  push to main runs those its change since main last passed affects, or none
  when its pull request's run already checked the same tree, and a nightly run
  runs every one.

## Evidence

- `dagger.toml` is the whole of the build's configuration on the host: the
  Dagger release the workspace targets, and each module with the clients it
  calls. Nothing else is installed or configured beside Dagger.

## Revisit when

- Dagger's 1.0 does not ship, or its engine's defects cost more runs than its
  cache saves.
- A repository must build where Dagger cannot run: no container runtime, or a
  policy against one. A rendered Makefile and Dockerfile from these modules'
  pins would then serve it, as kres's do.
