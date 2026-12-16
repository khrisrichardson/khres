# Demo

khres at work, one part at a time. Each part runs on its own and links to the
README that says how it works; the [README](../../README.md) says what khres is
and how to run it.

## 1. Generate a toolchain for a CLI

`dagger-generate` writes a toolchain module for a CLI from its repository, and
the reconcile does the rest: `dagger-generate/toolchains` writes the module from
its record, `dagger-generate/config` records it in `dagger.toml`,
`go-sdk/generate` writes its generated code, and, for a cobra or kingpin CLI,
its bindings generator writes one method per subcommand:

```bash
dagger call dagger-generate toolchain --repo=github.com/siderolabs/talos \
	--pkg=cmd/talosctl --about="the Talos Linux CLI" -y
dagger call transform reconcile -y

dagger call talosctl version with-exec --args=--client stdout
```

A CLI with no subcommands takes `--framework=flag`, and a formatter that exits
zero when it has findings takes `--silent-when-clean`:

```bash
dagger call dagger-generate toolchain --repo=github.com/mvdan/gofumpt --pkg=. \
	--name=gofumpt --framework=flag --silent-when-clean -y
dagger call transform reconcile -y
```

[`dagger/dagger`](../../toolchains/dagger/dagger#daggertoml) says how an install
is chosen and how `dagger.toml` and every toolchain module stay in step with
their sources.

## 2. khres runs against kres

`-W` points the workspace at any Git repository, so a check runs against another
repository with no change to it. kres, whose conventions khres follows, is the
natural one to try:

```bash
dagger check -W github.com/siderolabs/kres -m ./toolchains/golangci/golangci-lint/cmd/validate
dagger call gofumpt --source=https://github.com/siderolabs/kres --args=-l,. check
```

Both pass: golangci-lint, running kres's own `.golangci.yml`, reports nothing,
and gofumpt would change none of kres's Go files. To adopt a check, a repository
names its module in a `dagger.toml` of its own:

```toml
[modules.golangci-lint-validate]
source = "github.com/khrisrichardson/khres/toolchains/golangci/golangci-lint/cmd/validate"
```

## 3. Keep pins current

The pins read the network, so a reconcile runs them only when asked. It shows
the pins' change, and what that change reaches, before applying it:

```bash
dagger call transform reconcile --network
```

[`kubernetes-sigs/kustomize`](../../toolchains/kubernetes-sigs/kustomize#pin-transformers)
says how the pin transformers are found and the order they run in, and
[`git/git`](../../toolchains/git/git) gives the setter forms and how to run a
transformer under kustomize.

## 4. Why setters

One transformer over [`examples/setters`](../../examples/setters), a package of
deliberately stale manifests:

```bash
dagger call kustomize function --name=git/git changes --source=examples/setters
```

The decision
[pins are setters, bound by name](../decisions/0002-pins-are-setters-bound-by-name.md#alternatives)
weighs setters against Dependabot and Renovate.

## 5. A Talos cluster, kept current and checked

[`clusters`](../../clusters) holds an Omni cluster template and a fleet of plain
Talos configuration, whose Talos and Kubernetes versions are setters. A release
arrives through `transform/pins`, and the checks decide whether it is safe
before it lands. A Kubernetes version Talos does not support fails with Talos's
own message:

```text
version of Kubernetes 1.38.0 is too new to be used with Talos 1.14.7
```

```bash
dagger check omni-validate
dagger check talos-validate
dagger check cosign-validate
```

[`siderolabs/talos`](../../toolchains/siderolabs/talos#talos-validate) says what
each check holds and what the boot's integration suite asserts, and
[`sigstore/cosign`](../../toolchains/sigstore/cosign#cosign-validate) how
signatures are checked as a node checks them.

## 6. Minimal images, scanned, signed, with SBOMs and CBOMs

```bash
dagger call kustomize function --name=git/git \
	publish --address=ttl.sh/khres-git-git:1h \
	--signing-key=file://cosign.key --signing-password=env://COSIGN_PASSWORD
```

[`kubernetes-sigs/kustomize`](../../toolchains/kubernetes-sigs/kustomize#minimal-images)
says what an image holds, how it is signed and attested, and how to verify it;
[`golang/vuln`](../../toolchains/golang/vuln#prebuilt-binaries) how the tools
the workspace installs are scanned.

## 7. CI runs the same checks

[`.github/workflows`](../../.github/workflows) runs the checks a change reaches,
the cluster boot among them, one module's checks to a job, and publishes the
images with each weekly release of a commit whose checks passed. `omni.yaml`
creates the Omni cluster nightly.

## 8. Fuzzing

The parsers that read untrusted input have Go fuzz targets that check
properties, not just the absence of panics:

<!-- BEGIN fuzz -->

| Target                                                                                                              | Property                                                                                                                                                                                               |
| :------------------------------------------------------------------------------------------------------------------ | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`FuzzCompletions`](../../toolchains/spf13/cobra/cmd/generate/completions_fuzz_test.go#L14)                         | What a CLI's __complete prints yields only subcommands: never a directive, a flag, help or completion, and never a verb or help that runs onto another line.                                           |
| [`FuzzDateTagVersion`](../../toolchains/git/git/internal/transform/tagversion_fuzz_test.go#L54)                     | A dated tag is read as year.month.day, with a month and a day in range, and that nothing else is read as a date.                                                                                       |
| [`FuzzDiscoveryHostAllowlist`](../../toolchains/kubernetes-sigs/kustomize/pkg/transform/discovery_fuzz_test.go#L18) | A URL found in a setter comment is part of the comment, and that its host is on the allowlist: no lookalike such as github.com.evil.example or evil.example/github.com gets through.                   |
| [`FuzzIndex`](../../toolchains/kubernetes-sigs/kustomize/pkg/krm/fuzz_test.go#L17)                                  | A resource whose metadata reads is found by its own apiVersion, kind and name, by its name, and by its namespace, and that one whose metadata does not read is left out rather than failing the index. |
| [`FuzzLoad`](../../toolchains/golang/go/pkg/stability/stability_fuzz_test.go#L14)                                   | Go list -json output and the source it names, however malformed, load or fail without a panic, and that what loads analyzes.                                                                           |
| [`FuzzParse`](../../toolchains/dagger/dagger/pkg/reference/reference_test.go#L203)                                  | Every text Parse accepts writes back unchanged, so a reference has one spelling.                                                                                                                       |
| [`FuzzParsePins`](../../toolchains/dagger/dagger/pkg/workspace/parse_fuzz_test.go#L16)                              | A pin line read as pins renders back to its value: each setter's pinned value, put back in the template, is the value the line holds.                                                                  |
| [`FuzzPrefixedTagVersion`](../../toolchains/git/git/internal/transform/tagversion_fuzz_test.go#L15)                 | A version read out of a tag name is the tag's own suffix, as written, after a prefix with no digits, and is at least major.minor.                                                                      |
| [`FuzzRead`](../../toolchains/dagger/dagger/pkg/ratchet/bounds_test.go#L95)                                         | Whatever Read accepts, Write writes as a file that Read reads back as the same bounds.                                                                                                                 |
| [`FuzzRegions`](../../toolchains/dagger/dagger/pkg/workspace/parse_fuzz_test.go#L52)                                | A line added inside a region changes that region's content and nothing of the text around it, which is what lets a generator own a region of a file another owns the rest of.                          |
| [`FuzzTemplate`](../../toolchains/kptdev/krm-functions-catalog/pkg/setters/setters_fuzz_test.go#L127)               | Default reads a comment as kpt's own pattern for a setter comment does, so a key read without a pattern reads the same comments.                                                                       |
| [`FuzzValues`](../../toolchains/kptdev/krm-functions-catalog/pkg/setters/setters_fuzz_test.go#L20)                  | A value read against a template renders back to itself: Render undoes Values wherever Values reads one.                                                                                                |
| [`FuzzWrite`](../../toolchains/kptdev/krm-functions-catalog/pkg/setters/setters_fuzz_test.go#L54)                   | A setter's value written into YAML in place reads back as that value at every scalar whose template names it, that no line Write does not report changes, and that writing again changes nothing.      |

<!-- END fuzz -->

`go-validate/modules/test` runs their seed inputs with every other test. To fuzz
one, through the golang module:

```bash
dagger call golang --source=. \
	with-work-dir --path=toolchains/git/git/internal/transform test \
	with-exec --args=.,-run,^$,-fuzz,PrefixedTagVersion,-fuzztime,2m stdout
```
