// Package main is a Dagger module that checks the workspace's kpt setters: that
// each names where its value comes from and writes one value, and that each
// pinned value's key mirrors its setter.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// KrmFunctionsCatalogValidate checks the workspace's kpt setters.
type KrmFunctionsCatalogValidate struct{}
