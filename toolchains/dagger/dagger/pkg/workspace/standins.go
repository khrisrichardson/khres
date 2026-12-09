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

// ClusterTemplates stands, among the patterns a Files reads, for the
// workspace's Omni cluster templates, among the YAML no generator writes, and
// the patch files they name.
const ClusterTemplates = "omni:templates"

// TalosFleets stands, among the patterns a Files reads, for every file of the
// workspace's Talos fleets: everything below each fleet's root.
const TalosFleets = "talos:fleets"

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

// The collections: what a Files may name in its Members, a check for each
// member of a collection.

// GoModulePackages are the workspace's Go modules, each keyed by its directory.
// A member reads the Go packages of its module and of every module its go.mod
// replaces with a directory of the workspace, to the end of that chain, since
// loading its packages loads theirs.
const GoModulePackages = "go:module-packages"

// GoModuleTests are the workspace's Go modules, each keyed by its directory,
// as their tests read them: what a member of GoModulePackages reads, and every
// file of its own module, which a test may open as it runs.
const GoModuleTests = "go:module-tests"
