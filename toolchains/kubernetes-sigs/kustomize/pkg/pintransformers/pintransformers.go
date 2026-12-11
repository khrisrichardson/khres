// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package pintransformers names what finding the workspace's pin transformers
// reads, as the kustomize module's Functions finds them, so a check or
// generator that runs them declares the reads it rests on rather than
// repeating them.
package pintransformers

const (
	// API is the package of a toolchain's Transformer API, which, with its
	// Function, makes the toolchain a pin transformer.
	API = "api/v1alpha1"
	// Function is the package of a pin transformer's KRM function.
	Function = "cmd/transform"
)

// Reads are the patterns of the files that say which toolchains are pin
// transformers, and what each is built with: each toolchain's go.mod, whose
// replace directives name the directories it is built with, the files of its
// Transformer API, and its function's main package. What a pin transformer is
// built from is found from them: discover.PinTransformers stands for it.
var Reads = []string{
	"toolchains/*/*/go.mod",
	"toolchains/*/*/" + API + "/*",
	"toolchains/*/*/" + Function + "/main.go",
}
