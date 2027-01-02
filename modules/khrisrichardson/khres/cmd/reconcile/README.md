<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# reconcile

A Dagger module for any workspace. It runs the generators of every Dagger module
of the workspace to a fixed point, and plans the checks a change affects,
through the engine's [`reconcile`](../../engine/reconcile) package. It is apart
from the engine because it imports each package here that registers a concept a
check or a generator can name, so the engine imports none of them.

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
the module's own generators. `transform/docs`, which reads what most others
write, runs again when one of them changes that. A new generator, in a new
module or an existing one, is found and run in the same reconcile. One that
reads the network runs once in a reconcile, and the log names it when what it
reads changed after that: run the reconcile again until it changes nothing.
`go-sdk/generate` writes the SDK code of the modules the changes reach, or of
every module when they don't tell which, and the reconcile's log says which and
why. The decision
[a change runs what it affects](../../../../../docs/decisions/0009-a-change-runs-what-it-affects.md)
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

Install it by the commit of a release, as the
[root README](../../../../../README.md#from-another-repository) shows:

```bash
at=github.com/khrisrichardson/khres/modules
dagger install "$at/khrisrichardson/khres/cmd/reconcile@$COMMIT"
```

It then plans and runs the checks and generators of every module that the
workspace's `dagger.toml` installs, the workspace's own and the pinned ones. A
module of the workspace's own says what its functions read and write
[as data](#functions-stated-as-data), in any language, or in Go as the modules
here do.

A declaration in Go can name a kind of file, or a part of one, that a package
registers when it is imported.
[`registrations.gen.go`](registrations.gen.go) imports each such package here. A
workspace that registers a kind of its own needs a module that imports that
package too, and can start from a copy of this one. A reconcile that meets a
kind it doesn't know fails and names it.

Run the first reconcile with `--network`. A generator may read what only one
that reads the network writes: `pins/floors` fails until `pins/advisories` has
written `advisories.json`.

What a pinned generator writes in its own module, such as its version or its
lock, is that module's repository to keep. It writes nothing of it anywhere
else, and the reconcile leaves it out. `reconcile/paths` leaves out the
functions of a pinned module for the same reason: its own repository holds it to
the paths it names.

## Functions stated as data

A module in any language can state what its functions read and write in a
`declarations.yaml` beside its manifest, and a workspace can state it beside its
`dagger.toml` for a module it can't edit. Each function states its `inputs`, as
patterns from the root of the workspace, or `inputs: []` when it reads none of
its files. A function with no `inputs`, or with a pattern that can match no
file, such as `../src/**`, is refused: no change would ever run it.

Nothing in such a function holds it to what is stated, so `reconcile/paths`
compares the two. It fails on a name that is no generator or check, which would
state nothing. It fails too on a file that Dagger gives a function, by the
default path of an argument, and that its inputs leave out: a change to the file
would not run the function. State the file as an input, or have the argument
ignore it. What a constructor is given is not compared, since not every function
of the module reads it. Nor are the inputs of a function of a pinned module,
which Dagger gives files of its own repository: read its code before you state
them, since only the name is compared. The receipt notes each check that the
file beside its module doesn't name: every change runs it.

## Files marked generated

The checks of hand-written files and the formatters leave out a file that a
`.gitattributes` marks `linguist-generated` or `gitlab-generated`: the stale
check of its generator judges it. `reconcile/marks` fails on a marked file that
no generator declares it writes whole, since then no check judges it at all.

Say above a mark what else writes the files, and why: a tool, or a generator
that declares nothing, such as one written in another language than Go or pinned
from someone else. The comment holds for the entries right below it, up to a
blank line:

```gitattributes
# written by buf: the API's stubs, from its .proto files
*.pb.go linguist-generated
```

The receipt notes each such mark. Read those notes in a review, since a change
can add a mark and its comment at once. It notes too each generator that
declares nothing, and each file whose generator follows the network or is
skipped, since no check judges a change to those either. The check goes by what
a generator declares, so it passes a file that a generator's pattern names and
that the generator never writes.
