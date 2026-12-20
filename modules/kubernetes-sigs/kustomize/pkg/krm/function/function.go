// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package function finds the KRM functions of a source, and the config API
// each serves, from what Go and their CustomResourceDefinitions declare, each
// by its Go module's path, and names what finding them reads, so a check or
// generator that runs them declares the reads it rests on rather than
// repeating them.
package function
