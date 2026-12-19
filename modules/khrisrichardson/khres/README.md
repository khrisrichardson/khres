# khrisrichardson/khres

The concepts this repository owns, rather than a tool it wraps. Each package is
named for what it does, in established words, and depends only on the packages
below it: `reference` on nothing here, `forge` on `reference`, and `checks` on
`forge`, `reference` and the engine.

<!-- BEGIN library -->

| Package                                        | What it does                                                                                                                                                                                                                | Plain Go |
| :--------------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/advisories`](pkg/advisories)             | Registers the sources of a workspace's known vulnerabilities, one for each ecosystem whose packages the workspace pins, and writes and applies the file that records them                                                   | no       |
| [`pkg/checks/ratchet`](pkg/checks/ratchet)     | Holds a count that may only fall                                                                                                                                                                                            | yes      |
| [`pkg/checks/stability`](pkg/checks/stability) | Measures how stable each package of a repository is, and reports a package that depends on a less stable one, after Robert Martin's Stable Dependencies and Stable Abstractions principles                                  | yes      |
| [`pkg/forge`](pkg/forge)                       | Orders issues by the blockers each one declares, on any forge                                                                                                                                                               | yes      |
| [`pkg/invocation`](pkg/invocation)             | Holds a check's receipt: what tool ran, what it examined, whether it executed successfully, and what it found, modeled on SARIF 2.1.0's invocation object and its run's results, with SARIF's own field names               | yes      |
| [`pkg/layout`](pkg/layout)                     | Names where this repository keeps its projects: one per upstream repository, at modules/\<owner>/\<repo>, each with a README                                                                                                | yes      |
| [`pkg/pins`](pkg/pins)                         | Reads a workspace's pins: the values of YAML files that a `# kpt-set` setter writes, as kpt's setters package reads one, in the files kpt's .krmignore does not leave out, and finds the pin transformers that resolve them | no       |
| [`pkg/reference`](pkg/reference)               | Parses and writes cross-references: a citation in code, a comment or a document of a rule, a decision, an issue or other code, in one grammar a machine can read                                                            | yes      |

<details><summary>pkg/advisories</summary>

Package advisories registers the sources of a workspace's known vulnerabilities,
one for each ecosystem whose packages the workspace pins, and writes and applies
the file that records them.

A source names the packages the workspace pins in its ecosystem, from that
ecosystem's own files, reads their advisories from its database, and raises each
pin below a fix to the fix. The package that knows an ecosystem registers its
source in init, as a part's owner registers the part, so a consumer that writes
or applies the file names no ecosystem: it reads one section of the file for
each registered source, keyed by the source's name.

</details>

<details><summary>pkg/checks/ratchet</summary>

Package ratchet holds a count that may only fall. A ratchet is a counter, code
that counts something in a tree such as unknown values or oversized files, and a
bound: the most the count may be. A change may lower a bound, never raise it,
and the count may never exceed it, so a backlog that can't be fixed at once can
only shrink.

Bounds are data written by one writer, Tighten, which lowers each bound to its
count; a staleness check of that writer keeps the bounds tight, so a count that
falls takes its bound with it.

A change that edits a counter is judged by the counter it brings, not the one it
replaces, and must not move that counter's bound in the same change when the two
counters disagree on the tree: otherwise a change could redefine what it is
measured by and lower the bar to pass, or be measured by the old counter and
fail every change after it.

</details>

<details><summary>pkg/checks/stability</summary>

Package stability measures how stable each package of a repository is, and
reports a package that depends on a less stable one, after Robert Martin's
Stable Dependencies and Stable Abstractions principles.

A package's instability is its efferent couplings (the repository's packages it
imports) over its total couplings (those plus the repository's packages that
import it): 0 is depended on and depends on nothing, 1 the reverse. Its
abstractness is the share of its named types that are interfaces. Its distance
from the main sequence, |abstractness + instability - 1|, is 0 for a package as
abstract as it is stable, and grows for one that is concrete and depended on, or
abstract and depended on by nothing.

Only the repository's own packages count: a dependency outside it is neither an
efferent coupling nor measured.

</details>

<details><summary>pkg/forge</summary>

Package forge orders issues by the blockers each one declares, on any forge.

An issue declares its blockers in one line of its body, in the reference grammar
of package reference:

```text
blocked-by: issue:#250, issue:github.com/owner/name#12, upstream:github.com/dagger/dagger#11072
```

A reference that leaves the repository out means the issue's own repository. The
line travels with the issue's text, so it reads the same on every forge,
whatever links the forge keeps or enforces. Order reports, across the issues it
is given, which are ready, which wait and on what, and every cycle.

</details>

<details><summary>pkg/invocation</summary>

Package invocation holds a check's receipt: what tool ran, what it examined,
whether it executed successfully, and what it found, modeled on SARIF 2.1.0's
invocation object and its run's results, with SARIF's own field names.

A check ends in one of three outcomes, and the receipt alone decides which:
clean, a successful execution that examined at least one input and found
nothing; findings, a successful execution with results; and could not run,
anything else. A run that examined nothing, or whose tool names no version,
could not run, since a pass from it would say nothing. Both findings and could
not run block; only the receipt tells them apart.

The receipt flattens a SARIF run that has one invocation: the run's tool,
artifacts and results sit beside the invocation's executionSuccessful. SARIF has
no count of what a tool examined, since a run's artifacts may list only some of
them, so the count goes in the invocation's property bag, SARIF's extension
point (§3.8). Every field maps to SARIF.

</details>

<details><summary>pkg/layout</summary>

Package layout names where this repository keeps its projects: one per upstream
repository, at modules/\<owner>/\<repo>, each with a README.

It is this repository's own layout, which only this repository's own modules
read; the library modules find what they need from dagger.toml and what each
module declares.

</details>

<details><summary>pkg/pins</summary>

Package pins reads a workspace's pins: the values of YAML files that a \`#
kpt-set\` setter writes, as kpt's setters package reads one, in the files kpt's
.krmignore does not leave out, and finds the pin transformers that resolve them.
It owns what the engine knows of them, and registers it from its init: the parts
of a file a generator may own of its pins, with declaration.RegisterPart, and
the stand-ins Files, for the files that hold pins, and Transformers, for what
the pin transformers are built from, with discovery.Register.

It rests on the engine's discovery, tree and workspace packages, on Go's module
package, for the files a pin transformer's Go packages embed, on kpt's setters
and krmignore packages, and on the layout of a pin transformer that kustomize's
krm/function package names. It reads a tree.Tree, with no Dagger in it.

</details>

<details><summary>pkg/reference</summary>

Package reference parses and writes cross-references: a citation in code, a
comment or a document of a rule, a decision, an issue or other code, in one
grammar a machine can read.

```text
reference = kind ":" [ repository ] [ "//" path ] [ "#" anchor ] [ "@" stamp ]
kind      = "code" | "decision" | "rule" | "issue" | "upstream"
stamp     = "sha256:" 64 hex | 14 digits "-" 12 to 64 hex
```

The repository is named, such as github.com/owner/name, or left out to mean the
repository the reference is written in, so a reference to its own repository
needs no rewrite when the repository moves; In names it. Two slashes end the
repository and start the path inside it, as go-getter, Terraform and kustomize
write a repository's subdirectory, since a repository's own path may have any
number of segments.

A decision is named, not numbered: its path is the record's name, the file name
without its number or extension, so renumbering the records moves no reference
to them.

An anchor is a stable name: a Go identifier such as Type.Method, a heading's
explicit id, or a rule's key. A line number or a section number moves when the
text around it does, so neither is an anchor. An issue has no path, and its
anchor is its tracker's stable id: a forge's number, or the slug of a tracker
kept in files, though never one cut short with a trailing dot. An upstream issue
is always another repository's, so it names the repository:

```text
code:github.com/owner/name//pkg/tree#Files.Glob
decision://releases-are-cut-weekly-from-the-commits#decision
issue:github.com/owner/name#250
issue:#2026-12-14-cache-split
upstream:github.com/dagger/dagger#11072
```

A stamp makes a reference live or evidence. A live reference ("this implements
X") carries the digest of the node it cites, and a change to that node makes it
stale. An evidence reference ("measured at Y") carries the time and commit it
was made at, in the form of a Go pseudo-version's suffix, and is frozen. A
reference with no stamp names its target alone; tooling writes the stamp, never
a person.

</details>

<!-- END library -->

```bash
cd modules/khrisrichardson/khres/pkg && go test ./...
```
