// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package v1alpha1 defines the git.git.khres.dev Transformer API,
// which pins Git tags and branches.
//
// Each pin is verified by the commit it names, which a build checks out.
//
// +groupName=git.git.khres.dev
// +kubebuilder:validation:Required
package v1alpha1

//go:generate controller-gen crd paths=./... output:crd:dir=.

const (
	// Group is the API group of the Transformer resource.
	Group = "git.git.khres.dev"
	// Version is the API version of the Transformer resource.
	Version = "v1alpha1"

	// KindTransformer is the kind of the Transformer resource.
	KindTransformer = "Transformer"
)
