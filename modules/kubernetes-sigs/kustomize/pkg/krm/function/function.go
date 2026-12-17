// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package function names what finding the workspace's KRM functions reads,
// as the kustomize module's Functions finds them, so a check or
// generator that runs them declares the reads it rests on rather than
// repeating them. It registers PinTransformers with the engine's discovery,
// so a Files that reads it reads what the pin transformers are built from.
//
// It rests on the engine's discovery, tree and workspace packages, and reads
// a tree.Tree, with no Dagger in it.
package function

const (
	// API is the package of a toolchain's Transformer API, which, with its
	// Function, makes the toolchain a pin transformer.
	API = "api/v1alpha1"
	// Function is the package of a pin transformer's KRM function.
	Function = "cmd/transform"
)

// Inputs are the patterns of the files that say which toolchains are pin
// transformers, and what each is built with: each toolchain's go.mod, whose
// replace directives name the directories it is built with, the files of its
// Transformer API, and its function's main package. What a pin transformer is
// built from is found from them: PinTransformers stands for it.
var Inputs = []string{
	"modules/*/*/go.mod",
	"modules/*/*/" + API + "/*",
	"modules/*/*/" + Function + "/main.go",
}
