// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package v1alpha1 defines the cli.npm.khres.dev Transformer API,
// which pins npm packages.
//
// Each pin is verified by the npm registry's signature, which npm audit
// signatures checks.
//
// +groupName=cli.npm.khres.dev
// +kubebuilder:validation:Required
package v1alpha1

//go:generate controller-gen crd paths=./... output:crd:dir=.

const (
	// Group is the API group of the Transformer resource.
	Group = "cli.npm.khres.dev"
	// Version is the API version of the Transformer resource.
	Version = "v1alpha1"

	// KindTransformer is the kind of the Transformer resource.
	KindTransformer = "Transformer"
)
