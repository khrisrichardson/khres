// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pintransformers is what finding the workspace's pin transformers
// reads, as the kustomize module's Functions finds and builds them, so a check
// or generator that runs them declares the reads it rests on rather than
// repeating them.
package pintransformers

// Reads are the patterns of the files Functions reads: the Go modules of each
// toolchain, whose Transformer API and KRM function make it a pin transformer,
// and of the toolchains its go.mod replaces, which it is built with. What
// their packages embed is found, not named: workspace.PinTransformers adds it.
var Reads = []string{"toolchains/**/*.go", "toolchains/**/go.mod", "toolchains/**/go.sum"}
