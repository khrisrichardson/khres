// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package api holds the CustomResourceDefinition of the go-containerregistry.google.khres.dev
// Transformer, which a program that loads one checks it against. The types are
// in a package for each version, none of which embeds the file: controller-gen
// writes it from them, so a package that only uses the types is not built from it.
package api

import (
	// Imported for the go:embed directive below.
	_ "embed"
)

// TransformerCRD is the CustomResourceDefinition of the Transformer, as krm.Load
// and krm.LoadConfig take it.
//
//go:embed v1alpha1/go-containerregistry.google.khres.dev_transformers.yaml
var TransformerCRD string
