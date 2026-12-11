# 8. Boot the clusters inside Dagger, as a check

## Context

The clusters are Talos machine configuration: Omni cluster templates, each with
patches for time sync, volumes, KubeSpan and image verification. Static checks
catch a great deal. Every patch is a typed document, each node's configuration
renders, and `talosctl validate --strict` accepts it. None of them shows that
the configuration does what its patches say once a node runs it: that clocks
sync, that the build-cache volume is ready, that KubeSpan finds its peers, that
every kube-system image passes the nodes' own image verification. Those are
properties of a running cluster, and the usual way to test them is a cluster
kept for the purpose, or a manual boot before a release.

## Decision

`talos-validate/boot` boots each cluster template's cluster inside Dagger and
runs an integration suite against it. Each template gets a control plane and a
worker, rendered from its patches as the clusters check renders them, from fresh
secrets, so no two runs share a cluster's identity, and run as Talos nodes by
the `talos` module, with a discovery service of their own in place of the public
one. The suite bootstraps etcd, waits until `talosctl health` passes, then reads
back, through the Talos and Kubernetes APIs, what the template's patches
configure.

It is a check, `talos-validate/boot`, so it gates a merge as every other check
does. It declares what it reads, the clusters and the integration suite, and is
built from the modules that boot them, so a pull request runs it only when it
changes one of those ([11](0011-a-change-runs-what-it-reaches.md)), and a push
to main when its change since main last passed does. The nightly run runs it
always, for what moves without a change here, such as an image a node pulls.

## Alternatives

- **A standing test cluster.** Its best case is realism: real hardware, real
  network, long-lived state. It is shared state, drifts from the templates, and
  costs money whether or not anything changed.
- **`talosctl cluster create` on the host.** Its best case is speed and Talos's
  own tooling. It needs Docker on the host and privileges there, and runs at
  whatever Talos the host has, outside the pins.
- **A function run by a workflow of its own**, on the paths that workflow lists.
  Its best case is a `dagger check` that stays fast. A change can merge before
  its boot fails, and the paths are a list kept by hand beside what the boot
  reads.
- **Static checks only.** Their best case is cost. They prove the configuration
  is accepted, not that it works.

## Costs

- **Minutes per run.** A pull request that reaches the clusters waits for a
  boot, and `dagger check` with no arguments boots every cluster, so a laptop
  that wants only the fast checks names them.
- **Privilege.** Talos nodes in containers need privileged containers, which the
  engine grants to the `talos` module's services.
- **Not hardware.** Disks are files and the network is the engine's, so the
  suite proves the configuration, not the machines it will run on. Talos derives
  a node's KubeSpan identity from its first physical link, which a node in a
  container lacks, so inside Dagger the suite skips its KubeSpan peer test, by
  Talos's own condition.

## Evidence

- The suite asserts what `talosctl health` does not: synced clocks, ready system
  volumes, the workers' build-cache volume declared, KubeSpan enabled, and every
  kube-system pod running past image verification, the last of which exercises
  decision 7's policy on a real node.
- A private discovery service means a run reaches nothing outside the engine for
  cluster membership, so runs do not interfere with each other or with real
  clusters.

## Revisit when

- Boots get slow or flaky enough that pull requests wait on them for changes
  that cannot break a boot; what the check declares it reads should then narrow.
- The clusters move to hardware whose properties matter to the patches, such as
  disk layouts; a boot on that hardware would then be the test.
