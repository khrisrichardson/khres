# reconcile

The workspace's planner: it runs the generators of every Dagger module of the
workspace to a fixed point, and plans the checks a change reaches, through the
engine's [`reconcile`](../../../modules/khrisrichardson/khres/engine/reconcile)
package. It is the workspace's own module, beside [`transform`](../transform),
not the engine's, because it imports each package that registers a concept the
workspace's checks name, so the engine imports none of them. A repository that
uses the engine writes the same small module, importing the concepts its own
checks name.

`reconcile dagger-workspace` regenerates what a change leaves out of date. The
change is the checkout's uncommitted changes, or, with `--base`, everything
since that commit; it runs the generators the change reaches and writes what
they generate:

```bash
# what the changes reach
dagger call reconcile dagger-workspace -y
# every generator
dagger call reconcile dagger-workspace --all -y
# and those that read the network, such as the pins
dagger call reconcile dagger-workspace --network -y
```

The changes wake each generator that reads what they changed, or whose code they
changed, and what each writes wakes the next, until none changes anything. Each
declares what it reads and writes, and a run that writes beyond its declaration
fails. A generator that writes a file another reads, or is built from, runs
first, so an edit to a module's Go code runs `go-sdk/generate` before the
module's own generators, and `transform/docs`, which reads what the others
write, runs after them. A new generator, in a new module or an existing one, is
found and run in the same reconcile. The decision
[a change runs what it reaches](../../../docs/decisions/0009-a-change-runs-what-it-reaches.md)
says why.

CI asks the same of a pull request, from the commit it is based on, and of a
push to main, from main's last commit that passed:

```bash
base=$(git merge-base origin/main HEAD)
# the checks the change reaches, by module
dagger call reconcile plan --base="$base"
# what it wakes, and the paths it touches that no check narrower than the
# whole tree reads
dagger call reconcile reach --base="$base"
# fails when a generated file is out of date
dagger call reconcile reconciled --base="$base"
# every generator, ties broken the other way
dagger call reconcile reconciled --all --reverse
```

`reconcile plan` gives each module's checks and nothing of CI's own. This
repository's CI adds the cache volumes each job restores and keeps with
`dagger call transform caches --plan=<plan>`, since which it keeps, within what
GitHub keeps for a repository, is its own policy, and spreads the lint and the
tests of every Go module over several jobs, when a change reaches all of them,
with `dagger call transform shards --plan=<plan>`, and runs the checks that read
the Git history in one job with `dagger call transform commits --plan=<plan>`,
and those of the short modules in another with
`dagger call transform shared --plan=<plan>`, which also fails when the plan
names a check Dagger does not find.
