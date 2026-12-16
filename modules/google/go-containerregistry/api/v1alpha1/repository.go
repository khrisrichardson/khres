// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

// OciRepository is the OCI image whose tags are read.
type OciRepository struct {
	// Name is the image name, e.g. gcr.io/distroless/base. The default is the name of the
	// Transformer.
	// +optional
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
}
