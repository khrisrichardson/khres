// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package v1alpha1 defines the coderabbit.coderabbitai.khres.dev Transformer
// API, which pins the CodeRabbit CLI's release archives.
//
// Each pin is verified by its digest alone, which the release's SHA256SUMS
// records.
//
// +groupName=coderabbit.coderabbitai.khres.dev
// +kubebuilder:validation:Required
package v1alpha1

//go:generate controller-gen crd paths=./... output:crd:dir=.

const (
	// Group is the API group of the Transformer resource.
	Group = "coderabbit.coderabbitai.khres.dev"
	// Version is the API version of the Transformer resource.
	Version = "v1alpha1"

	// KindTransformer is the kind of the Transformer resource.
	KindTransformer = "Transformer"
)
