// Package main is a Dagger module of the generators that lay out YAML as kyaml
// writes it, and pin each KRM function's example package.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// KustomizeTransform lays out YAML as kyaml writes it, and pins the examples of
// KRM functions.
type KustomizeTransform struct{}
