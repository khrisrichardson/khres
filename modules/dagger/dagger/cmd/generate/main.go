// Package main is a Dagger module that writes what a workspace records of its
// Dagger modules: Config records the modules, and the clients each imports, in
// dagger.toml.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// DaggerGenerate writes what a workspace records of its Dagger modules.
type DaggerGenerate struct{}
