// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

// The stand-ins: patterns a Files may read that stand for files no pattern can
// name ahead of time, since other files name them.

// GoEmbeds stands, among the patterns a Files reads, for the files the
// workspace's Go packages embed, which their //go:embed directives name.
const GoEmbeds = "go:embed"

// KustomizeReferences stands, among the patterns a Files reads, for what the
// workspace's kustomizations build from, as kustomize reads them: each
// kustomization's directory, and the files and directories it names.
const KustomizeReferences = "kustomize:references"

// GoModuleFiles stands, among the patterns a Files reads, for every file of
// the workspace's Go modules, which a test may open as it runs: everything
// below each directory with a go.mod.
const GoModuleFiles = "go:modules"

// PinnedFiles stands, among the patterns a Files reads, for what Pins reads
// that bears on its pins: the .krmignore, and each YAML file it does not
// ignore with a line that names a setter, of which a reader holds only those
// lines.
const PinnedFiles = "kpt:pins"

// PinTransformers stands, among the patterns a Files reads, for what the
// workspace's pin transformers are built from: the Go packages of each
// toolchain with a Transformer API and a KRM function, and of the directories
// its go.mod replaces, with what they embed.
const PinTransformers = "kustomize:pin-transformers"

// ShellScripts stands, among the patterns a Files reads, for the workspace's
// shell scripts, as shfmt -f finds them: by a shell's extension, or by a
// shebang that names one.
const ShellScripts = "shell:scripts"
