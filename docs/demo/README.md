# Demo

Each part of the graph at work, one step at a time: what the repository
declares, what is generated from it, how a reconcile settles, which checks a
change reaches, and how pins, images and CI fit in. Each step links to the
README that says how it works; the [README](../../README.md) says what khres is.

## Discovering what the repository declares

Nothing lists the checks or generators. Dagger finds them from the modules
`dagger.toml` names, and `dagger-generate/config` writes `dagger.toml` itself
from each module's code and imports:

```bash
dagger check -l
dagger generate -l
dagger generate --generator=dagger-generate/config -y
```

With no base, the plan is every check, by module, as JSON:

```bash
dagger call reconcile plan
```

## Generating the rest

[`generate`](../../.dagger/modules/generate) writes a module for a CLI from its
repository, and the reconcile does the rest: `generate/tools` writes the module
from its record, `dagger-generate/config` records it in `dagger.toml`,
`go-sdk/generate` writes its generated code, and, for a cobra or kingpin CLI,
its bindings generator writes one method per subcommand:

```bash
dagger call generate tool --repo=github.com/example/widget \
	--pkg=cmd/widget --project=modules/example/widget -y
dagger call reconcile dagger-workspace -y
```

[`dagger/dagger`](../../modules/dagger/dagger#writing-a-module-from-its-record)
says how an install is chosen, and how `dagger.toml` and every module stay in
step with their sources.

## The reconcile reaches a fixed point

A reconcile runs each generator a change wakes, then each that what those write
wakes, until none changes anything. Before it runs, `reach` says what the change
wakes; `reconciled` fails when a reconcile would change a committed file:

```bash
base=$(git merge-base HEAD origin/main)
dagger call reconcile reach --base="$base"
dagger call reconcile dagger-workspace --base="$base" -y
dagger call reconcile reconciled --base="$base"
```

[`reconcile`](../../.dagger/modules/reconcile) says how the order is chosen and
what a run that writes beyond its declaration does.

## A change reaches only the checks it touches

A check is reached through what it declares it reads, or the files it is built
from. The plan for a change since a commit is the checks it reaches, by module,
with the items of a collection it reaches only some of:

```bash
dagger call reconcile plan --base="$(git merge-base HEAD origin/main)"
```

The decision
[a change runs what it reaches](../decisions/0009-a-change-runs-what-it-reaches.md)
weighs this against running everything.

## Pins kept current

The pins read the network, so a reconcile runs them only when asked. Without
`-y`, it shows the pins' change, and what that change reaches, before applying
it:

```bash
dagger call reconcile dagger-workspace --network
```

One pin transformer over [`examples/setters`](../../examples/setters), a package
of deliberately stale manifests:

```bash
dagger call kustomize function \
	--name=github.com/khrisrichardson/khres/modules/git/git \
	changes --source=examples/setters
```

[`kubernetes-sigs/kustomize`](../../modules/kubernetes-sigs/kustomize#pin-transformers)
says how the pin transformers are found and the order they run in,
[`git/git`](../../modules/git/git#setters) gives the pin markers' forms, and the
decision
[pins are setters, bound by name](../decisions/0002-pins-are-setters-bound-by-name.md#alternatives)
weighs them against Dependabot and Renovate.

## Images built, scanned and signed

A KRM function's image holds the function and CA certificates alone. It builds
identically twice, has no fixable vulnerability, and is published signed, with
its SBOM, CBOM, VEX and SLSA provenance:

```bash
dagger check kustomize-validate/functions/reproducible
dagger check grype-validate/images/vulnerabilities
dagger call kustomize function \
	--name=github.com/khrisrichardson/khres/modules/git/git \
	publish --address=ttl.sh/khres-git-git:1h \
	--signing-key=file://cosign.key --signing-password=env://COSIGN_PASSWORD
```

[`kubernetes-sigs/kustomize`](../../modules/kubernetes-sigs/kustomize#minimal-images)
says what an image holds, how it is signed and attested, and how to verify it;
[`golang/vuln`](../../modules/golang/vuln#prebuilt-binaries) how the tools the
repository installs are scanned.

## CI runs the same checks

[`.github/workflows`](../../.github/workflows) asks `reconcile plan` for the
checks a change reaches, runs them with `dagger check`, one module's to a job,
and holds every generated file to its generator with `reconcile reconciled`, the
same commands as above.

## Trying a check on another repository

`-W` points Dagger at any Git repository, so a check runs against another
repository with no change to it. Both of these pass on
[kres](https://github.com/siderolabs/kres), whose conventions khres follows:

```bash
dagger check -W github.com/siderolabs/kres -m ./modules/golangci/golangci-lint/cmd/validate
dagger call gofumpt --source=https://github.com/siderolabs/kres --args=-l,. check
```

To adopt a check, a repository names its module in a `dagger.toml` of its own:

```toml
[modules.golangci-lint-validate]
source = "github.com/khrisrichardson/khres/modules/golangci/golangci-lint/cmd/validate"
```

## Fuzzing

The parsers that read untrusted input have Go fuzz targets that check
properties, not just the absence of panics:

<!-- BEGIN fuzz -->

| Target                                                                                                                  | Property                                                                                                                                                                                                                                                                                                       |
| :---------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`FuzzAlternatives`](../../modules/golangci/golangci-lint/cmd/validate/exclusions_test.go#L67)                          | The alternatives of a pattern match together what it matches, so counting them apart suppresses the same findings.                                                                                                                                                                                             |
| [`FuzzCheck`](../../modules/golang/go/pkg/directive/directive_fuzz_test.go#L14)                                         | A module whose go directive names what its violation wants has none: Check never asks for a release that it then refuses.                                                                                                                                                                                      |
| [`FuzzCheckTrailers`](../../modules/conventional-commits/conventionalcommits.org/pkg/release/trailers_fuzz_test.go#L72) | CheckTrailers never says git leaves unread a trailer it read: for a message whose last paragraph is exactly the trailers git printed, and whose body holds no line shaped as a trailer, every line shaped as one is one git read.                                                                              |
| [`FuzzCompletions`](../../modules/spf13/cobra/cmd/generate/completions_fuzz_test.go#L14)                                | What a CLI's \_\_complete prints yields only subcommands: never a directive, a flag, help or completion, and never a verb or help that runs onto another line.                                                                                                                                                 |
| [`FuzzDateTagVersion`](../../modules/git/git/internal/transform/tagversion_fuzz_test.go#L54)                            | A dated tag is read as year.month.day, with a month and a day in range, and that nothing else is read as a date.                                                                                                                                                                                               |
| [`FuzzDeclared`](../../modules/khrisrichardson/khres/engine/ownership/declarations/read_fuzz_test.go#L17)               | Declared reads any source of a generator's module without failing the process, returns no declarations with an error, and reads the same declarations from the same source each time.                                                                                                                          |
| [`FuzzDiscoveryHostAllowlist`](../../modules/kubernetes-sigs/kustomize/pkg/transform/discovery_fuzz_test.go#L18)        | A URL found in a setter comment is part of the comment, and that its host is on the allowlist: no lookalike such as github.com.evil.example or evil.example/github.com gets through.                                                                                                                           |
| [`FuzzFormat`](../../modules/kubernetes-sigs/kustomize/pkg/yaml/layout/layout_test.go#L100)                             | What Format writes is laid out already: formatting it again changes nothing.                                                                                                                                                                                                                                   |
| [`FuzzGenerated`](../../modules/khrisrichardson/khres/engine/git/attributes/attributes_fuzz_test.go#L19)                | A .gitattributes is read a line at a time: whatever the rest of it holds, macros in terms of each other too, a last line that names a file decides whether that file is generated.                                                                                                                             |
| [`FuzzIndex`](../../modules/kubernetes-sigs/kustomize/pkg/krm/fuzz_test.go#L17)                                         | A resource whose metadata reads is found by its own apiVersion, kind and name, by its name, and by its namespace, and that one whose metadata does not read is left out rather than failing the index.                                                                                                         |
| [`FuzzLineCommentRegions`](../../modules/khrisrichardson/khres/engine/declaration/model/parse_fuzz_test.go#L31)         | A line added inside a region marked by line comments changes that region's content and nothing of the text around it, as FuzzRegions checks of one marked by HTML comments.                                                                                                                                    |
| [`FuzzLoad`](../../modules/khrisrichardson/khres/pkg/checks/stability/stability_fuzz_test.go#L14)                       | Go list -json output and the source it names, however malformed, load or fail without a panic, and that what loads analyzes.                                                                                                                                                                                   |
| [`FuzzManagers`](../../modules/khrisrichardson/khres/engine/ownership/property_test.go#L71)                             | No part has two managers, as TestNoPartHasTwoManagers does, on files and declarations that go test's fuzzer finds.                                                                                                                                                                                             |
| [`FuzzMatch`](../../modules/sigstore/cosign/pkg/policy/match_fuzz_test.go#L16)                                          | A rule with no pattern governs nothing, and that for a well-formed reference, one the distribution reference grammar admits, a rule naming exactly its repository governs it, and its repository is its own normal form, as ImageRefs needs: it keys an image by its repository, which Match normalizes again. |
| [`FuzzNewest`](../../modules/conventional-commits/conventionalcommits.org/cmd/release/newest_fuzz_test.go#L17)          | The newest release is one of the tags, a full version with no prerelease, that no other such tag is above, and that there is none only when no tag is such a version.                                                                                                                                          |
| [`FuzzNewestRelease`](../../.dagger/modules/generate/newest_fuzz_test.go#L22)                                           | The newest release is one of the tags, three numbers after a v, that no other such tag is above, and that it is an error only when no tag is such a version.                                                                                                                                                   |
| [`FuzzOf`](../../modules/khrisrichardson/khres/outcome/outcome_fuzz_test.go#L15)                                        | No receipt, however malformed, is clean unless one invocation of a named tool executed, examined something and found nothing, that only a clean one gives no error, and that each of a receipt's forms says how it ended without a panic.                                                                      |
| [`FuzzParse`](../../modules/alecthomas/kingpin/cmd/generate/main_fuzz_test.go#L14)                                      | What parse reads from kingpin's --help-long output is only commands: each entry one line of words and a tab before its description, no word a flag or an argument placeholder, and never the help command.                                                                                                     |
| [`FuzzParse`](../../modules/conventional-commits/conventionalcommits.org/pkg/release/release_fuzz_test.go#L19)          | A change Parse reads holds a header's parts on one line each, that the header written back from them reads as the same change, and that a message Check admits is one Parse reads, and one Next counts without an error.                                                                                       |
| [`FuzzParse`](../../modules/golang/go/pkg/cbom/symbols_fuzz_test.go#L14)                                                | A function's name splits at one dot, into its package as the linker escaped it and the rest as written, and that the dot is in no type argument.                                                                                                                                                               |
| [`FuzzParse`](../../modules/khrisrichardson/khres/pkg/cli/record_fuzz_test.go#L11)                                      | A record Parse reads, written by Marshal, reads back as the same record, so a record generate writes again says what the one it read said.                                                                                                                                                                     |
| [`FuzzParse`](../../modules/khrisrichardson/khres/pkg/pins/parse_fuzz_test.go#L15)                                      | A pin line read as pins renders back to its value: each setter's pinned value, put back in the template, is the value the line holds.                                                                                                                                                                          |
| [`FuzzParse`](../../modules/khrisrichardson/khres/pkg/reference/reference_test.go#L184)                                 | Every text Parse accepts writes back unchanged, so a reference has one spelling.                                                                                                                                                                                                                               |
| [`FuzzParse`](../../modules/siderolabs/talos/pkg/port/port_fuzz_test.go#L15)                                            | Parse returns a port only with its mark, a release and at least one Talos file, each one word, and that the mark written back from the port reads as the same port.                                                                                                                                            |
| [`FuzzParseNpmPins`](../../modules/npm/cli/cmd/npm/pins_fuzz_test.go#L13)                                               | What it returns can be installed: at least one package, each with a name and a version, and none that a setter's query was read as.                                                                                                                                                                            |
| [`FuzzParseOverrides`](../../modules/npm/cli/cmd/npm/overrides_fuzz_test.go#L13)                                        | Each override read names a package, the version of it that is replaced and the one that replaces it, so none replaces every version.                                                                                                                                                                           |
| [`FuzzParsePackages`](../../modules/siderolabs/talos/cmd/transform/parse_fuzz_test.go#L49)                              | Each package of the module's own is one of the graph, with a module, and that every module is a package's of the graph.                                                                                                                                                                                        |
| [`FuzzParseRelease`](../../modules/siderolabs/talos/cmd/transform/parse_fuzz_test.go#L15)                               | What a release's compatibility program printed reads as two versions and at least one image, each one word, or as an error.                                                                                                                                                                                    |
| [`FuzzParseTrailers`](../../modules/conventional-commits/conventionalcommits.org/pkg/release/trailers_fuzz_test.go#L35) | ParseTrailers returns no trailers with an error, and that the trailers it reads, printed again as git prints them, read as the same trailers.                                                                                                                                                                  |
| [`FuzzPrefixedTagVersion`](../../modules/git/git/internal/transform/tagversion_fuzz_test.go#L15)                        | A version read out of a tag name is the tag's own suffix, as written, after a prefix with no digits, and is at least major.minor.                                                                                                                                                                              |
| [`FuzzRead`](../../modules/khrisrichardson/khres/pkg/checks/ratchet/bounds_test.go#L98)                                 | Whatever Read accepts, Write writes as a file that Read reads back as the same bounds.                                                                                                                                                                                                                         |
| [`FuzzRead`](../../modules/khrisrichardson/khres/pkg/pins/marker/marker_fuzz_test.go#L14)                               | Every pin Read returns stands on a line that holds its marker as written, in YAML and in Go, and that reading the same text again returns as many.                                                                                                                                                             |
| [`FuzzRead`](../../modules/open-telemetry/opentelemetry-collector/pkg/traced/traced_fuzz_test.go#L14)                   | A file of spans reads as one span an ID, in their order, or as an error, and that a summary of what reads gives no name a time below zero and no more names than it lists.                                                                                                                                     |
| [`FuzzRegions`](../../modules/khrisrichardson/khres/engine/declaration/model/parse_fuzz_test.go#L15)                    | A line added inside a region changes that region's content and nothing of the text around it, which is what lets a generator own a region of a file another owns the rest of.                                                                                                                                  |
| [`FuzzSelected`](../../modules/khrisrichardson/khres/engine/reconcile/workspace/selection_property_test.go#L61)         | The checks selected are those the change affects, as TestSelectedIsWhatIsAffected does, on workspaces that go test's fuzzer finds.                                                                                                                                                                             |
| [`FuzzSplice`](../../modules/davidanson/markdownlint-cli2/pkg/markdown/fenced/fenced_fuzz_test.go#L13)                  | Splice leaves any file as it is when no body changes, and that when one does, the file it returns holds the new bodies and the lines it held.                                                                                                                                                                  |
| [`FuzzTemplate`](../../modules/kptdev/krm-functions-catalog/pkg/setters/setters_fuzz_test.go#L130)                      | Default reads a comment as kpt's own pattern for a setter comment does, once each comment of the line is taken on its own, so a key read without a pattern reads the same comments.                                                                                                                            |
| [`FuzzValues`](../../modules/kptdev/krm-functions-catalog/pkg/setters/setters_fuzz_test.go#L20)                         | A value read against a template renders back to itself: Render undoes Values wherever Values reads one.                                                                                                                                                                                                        |
| [`FuzzWrite`](../../modules/kptdev/krm-functions-catalog/pkg/setters/setters_fuzz_test.go#L54)                          | A setter's value written into YAML in place reads back as that value at every scalar whose template names it, that no line Write does not report changes, and that writing again changes nothing.                                                                                                              |

<!-- END fuzz -->

`go-validate/modules/test` runs their seed inputs with every other test, and
`dagger call go-validate fuzz` fuzzes each of them for 30 seconds, as the
nightly run does. To fuzz one, through the golang module:

```bash
dagger call golang --source=. \
	with-work-dir --path=modules/git/git/internal/transform test \
	with-exec --args=.,-run,^$,-fuzz,PrefixedTagVersion,-fuzztime,2m stdout
```
