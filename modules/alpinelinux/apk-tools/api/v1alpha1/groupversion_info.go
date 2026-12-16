// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package v1alpha1 defines the apk-tools.alpinelinux.khres.dev Transformer API,
// which pins Alpine and Wolfi packages.
//
// Each pin is verified by its repository's signing key, which apk checks.
//
// +groupName=apk-tools.alpinelinux.khres.dev
// +kubebuilder:validation:Required
package v1alpha1

//go:generate controller-gen crd paths=./... output:crd:dir=.

const (
	// Group is the API group of the Transformer resource.
	Group = "apk-tools.alpinelinux.khres.dev"
	// Version is the API version of the Transformer resource.
	Version = "v1alpha1"

	// KindTransformer is the kind of the Transformer resource.
	KindTransformer = "Transformer"
)
