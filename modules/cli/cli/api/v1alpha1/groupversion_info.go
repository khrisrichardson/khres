// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package v1alpha1 defines the cli.cli.khres.dev Transformer API,
// which pins GitHub release assets.
//
// Each pin is verified by the signer cosign's policy names for its repository,
// read from the Sigstore bundle published beside it.
//
// +groupName=cli.cli.khres.dev
// +kubebuilder:validation:Required
package v1alpha1

//go:generate controller-gen crd paths=./... output:crd:dir=.

const (
	// Group is the API group of the Transformer resource.
	Group = "cli.cli.khres.dev"
	// Version is the API version of the Transformer resource.
	Version = "v1alpha1"

	// KindTransformer is the kind of the Transformer resource.
	KindTransformer = "Transformer"
)
