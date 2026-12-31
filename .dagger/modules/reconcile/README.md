<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# reconcile

The workspace's planner: it runs the generators of every Dagger module of the
workspace to a fixed point, and plans the checks a change affects, through the
engine's [`reconcile`](../../../modules/khrisrichardson/khres/engine/reconcile)
package. It is the workspace's own module, beside [`transform`](../transform),
not the engine's, because it imports each package that registers a concept the
workspace's checks name, so the engine imports none of them. A repository that
uses the engine writes the same small module, importing the concepts its own
checks name.

`reconcile dagger-workspace` regenerates what a change leaves out of date. The
change is the checkout's uncommitted changes, or, with `--base`, everything
since that commit; it runs the generators the change affects and writes what
they generate:

```bash
# what the changes affect
dagger call reconcile dagger-workspace -y
# every generator
dagger call reconcile dagger-workspace --all -y
# and those that read the network, such as the pins
dagger call reconcile dagger-workspace --network -y
```

The changes affect each generator that reads what they changed, or whose code
they changed, and what each writes affects the next, until none changes
anything. Each declares what it reads and writes, and a run that writes beyond
its declaration fails. A generator that writes a file another reads, or is built
from, runs first, so an edit to a module's Go code runs `go-sdk/generate` before
the module's own generators, and `transform/docs`, which reads what the others
write, runs after them. A new generator, in a new module or an existing one, is
found and run in the same reconcile. One that reads the network runs once in a
reconcile, and the log names it when what it reads changed after that: run the
reconcile again until it changes nothing. `go-sdk/generate` writes the SDK code
of the modules the changes reach, or of every module when they don't tell which,
and the reconcile's log says which and why. The decision
[a change runs what it affects](../../../docs/decisions/0009-a-change-runs-what-it-affects.md)
says why.

CI asks the same of a pull request, from the commit it is based on, and of a
push to main, from main's last commit that passed:

```bash
base=$(git merge-base origin/main HEAD)
# the checks the change affects, by module
dagger call reconcile plan --base="$base"
# what it affects, and the paths it touches that no check narrower than the
# whole tree reads
dagger call reconcile affected --base="$base"
# fails when a generated file is out of date; without --base or --all, it judges
# the uncommitted changes, and fails when there are none
dagger call reconcile reconciled --base="$base"
# every generator, ties broken the other way
dagger call reconcile reconciled --all --reverse
```

`reconcile plan` gives each module's checks and nothing of CI's own. This
repository's CI makes them jobs with `dagger call transform jobs --plan=<plan>`.
It adds the cache volumes each job restores and keeps, since which it keeps,
within what GitHub keeps for a repository, is its own policy. It spreads the
lint and the tests of every Go module over several jobs, when a change affects
all of them, and runs the checks that read the Git history in one job, and those
of the short modules in another. It fails when the plan names a check Dagger
does not find.

## In another repository

A repository can pin the modules here and reconcile with their generators. It
needs a `reconcile` module of its own, as this one is, for the packages that it
imports: a declaration can name a kind of file, or a part of one, that a package
registers when it is imported. A reconcile that meets one it doesn't know fails
and names it. [`registrations.gen.go`](registrations.gen.go) imports each of
those packages for the modules here, and
[`dagger-module.toml`](dagger-module.toml) and the Go files beside it are the
rest: copy them, and have `go.mod` require the packages at the commit of a
release.

Run the first reconcile with `--network`. A generator may read what only one
that reads the network writes: `pins/floors` fails until `pins/advisories` has
written `advisories.json`.

What a pinned generator writes in its own module, such as its version or its
lock, is that module's repository to keep. It writes nothing of it anywhere
else, and the reconcile leaves it out. `reconcile/paths` leaves out the
functions of a pinned module for the same reason: its own repository holds it to
the paths it names.
