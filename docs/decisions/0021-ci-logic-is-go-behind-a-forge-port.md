<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# 21. CI logic is Go behind a forge port

## Context

A forge's CI files are a programming environment of their own: YAML with
expressions, inline shell, and calls to the forge's API. Logic written there is
tested only by running CI, held to none of the linters or tests the rest of the
code meets, and tied to one forge. A repository that moves forge, or a consumer
on another forge, has to port it line by line.

Most of what CI asks the forge are facts about commits: which commit last
passed, which tree a run checked, how long each job took. Git can hold facts
about commits on every forge.

## Decision

- **Every CI decision is Go in the library**, held to the bar like any other
  code (not yet: #176). A forge's files declare only what the forge requires:
  triggers, permissions, runners, the job graph, and one call per step.
- **One command drives each step**: plan, check, reconcile, and retries on
  network errors, with no shell or `jq` around it (not yet: #178).
- **The forge's files are generated** from a forge-neutral job graph, with the
  generated-code header, and a staleness check holds them (not yet: #181).
  Moving forge means a new template and adapters, not porting logic.
- **The forge is reached through two ports.** What the tracker needs from a
  forge (issues, their links, rank and claims) and what CI needs (changes,
  checks, the merge queue, releases) are two interfaces in the library's `forge`
  package, not the engine's, so a store that only tracks work, such as files in
  the repository, implements the first alone (not yet: #236, #299). Each forge's
  adapter is a package beside them, built on that forge's API, through its
  maintained Go client or through a client generated from the schema it
  publishes, OpenAPI or GraphQL, for exactly the operations the ports use. An
  API needs no binary, so one Go adapter serves the host and Dagger alike, with
  no module of its own. An in-memory forge implements both ports, and it and
  every adapter run the same contract tests, so the neutrality can't pass
  vacuously (not yet: #182).
- **Facts about commits live in git.** A passing run on main writes a note on
  its commit, in a dedicated notes ref, naming the tree it checked, the base it
  checked from and each job's time. Later runs read the notes. The notes are a
  cache: losing one only makes the next run check everything (not yet: #177).
- **Landing is linear, and every commit on main is signed by an identity the
  repository trusts.** The port supports fast-forwarding an author's signed
  commits and a squash merge the forge signs with its own key. The verifier pins
  the trusted identities (not yet: #177).
- **Changes land through a merge queue in each repository**, which tests a
  change on top of those ahead of it. A check in that queue holds a change whose
  `Depends-On:` trailer names a change in another repository that hasn't landed,
  as issues are ordered by their `blocked-by:` line (not yet: #262). The queue
  is the forge's own where it has one, such as GitLab's merge trains, or Prow's
  Tide.
- **No tool this repository or its CI adopts needs Ansible or ZooKeeper.** A
  candidate that runs its jobs as Ansible playbooks or needs a ZooKeeper
  ensemble fails the adoption bar, however well it fits otherwise.

## Alternatives

- **The forge's CLI as the adapter**, such as `gh` or `glab`, wrapped as a
  module. Its best case is a command a person already knows. It puts a binary
  and a container between the engine and an HTTP API it could call directly, as
  the image transformer calls go-containerregistry rather than `crane`.
- **Logic in the forge's files**, as most repositories keep it. Its best case is
  no indirection: a reader sees each step's commands in place. That logic is
  untested, unlinted and bound to one forge.
- **A CI system that runs anywhere**, with its own server. Its best case is one
  definition for every forge. It is one more service to host, and the forge's
  own runners, permissions and triggers still have to be declared.
- **Zuul**, a gate that orders changes across repositories and code-review
  systems with a `Depends-On:` footer. Its best case is ordering across
  repositories that no per-repository queue gives. Its jobs are Ansible
  playbooks and it needs ZooKeeper, so it fails the adoption bar. Its
  `Depends-On:` trailer is kept, as the name for a change's cross-repository
  dependency.
- **The forge's API as the store of CI facts.** Its best case is no new storage.
  Every forge names and serves those facts differently, and some keep them only
  for a while.

## Costs

- **An adapter per forge and port**, and contract tests that grow with the port.
- **Generated workflow files.** A reader edits the job graph or a template, not
  the workflow.
- **A notes ref to write.** Only main writes it, in a job of its own that runs
  none of the checked code.

## Evidence

- `.github/workflows/`: the workflows the generator will render.
- [git notes](https://git-scm.com/docs/git-notes): notes attach data to a commit
  without changing it, in refs of their own.

## Revisit when

- Forges converge on one CI format, so a single template serves all of them.
