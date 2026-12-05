// Package main is a Dagger module that writes the import rules of the KRM
// functions' layering, which importvet-validate enforces.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// config is the name of an importvet rule file.
const config = ".importvet.yaml"

// ImportvetTransform writes the import rules importvet-validate enforces.
type ImportvetTransform struct{}
