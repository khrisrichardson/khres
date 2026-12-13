// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	// Imported for the go:embed directive below.
	_ "embed"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// TransformerCRD is the embedded CustomResourceDefinition of the Transformer.
//
//go:embed go-containerregistry.google.khres.dev_transformers.yaml
var TransformerCRD string

// +kubebuilder:object:root=true

// Transformer resolves the newest matching tag of an OCI image, with its digest, and writes
// it into target resources.
type Transformer struct {
	metav1.TypeMeta   `json:",inline"  yaml:",inline"`
	metav1.ObjectMeta `json:"metadata" yaml:"metadata"`

	// Spec is the desired state of the transformer.
	// +optional
	Spec TransformerSpec `json:"spec,omitzero" yaml:"spec,omitempty"`
}

// TransformerSpec is the desired state of a Transformer.
type TransformerSpec struct {
	// OciRepository is the image whose tags are read.
	// +optional
	OciRepository *OciRepository `json:"ociRepository,omitempty" yaml:"ociRepository,omitempty"`

	// GitRef is the name of a Git Transformer, or a Git repository URL, whose resolved
	// version is the highest tag allowed.
	// +optional
	GitRef string `json:"gitRef,omitempty" yaml:"gitRef,omitempty"`

	// Filter limits which tags are candidates, by regular expression or exact match. The
	// default is a SemVer regular expression with named groups for each component.
	// +optional
	Filter *version.Filter `json:"filter,omitempty" yaml:"filter,omitempty"`

	// Policy chooses the winning tag among the candidates. The default is SemVer with the
	// constraints "*".
	// +optional
	Policy *version.Policy `json:"policy,omitempty" yaml:"policy,omitempty"`

	// Targets selects the resources to update, by group/version/kind, name, namespace, labels
	// or annotations. If empty, every resource is targeted.
	// +optional
	Targets []krm.TargetSelector `json:"targets,omitempty" yaml:"targets,omitempty"`

	// Paths lists the YAML fields to set to the selected tag and digest, in KRM path format.
	// +optional
	Paths []string `json:"paths,omitempty" yaml:"paths,omitempty"`

	// MutableTags lets a pinned tag name another digest than the one pinned, for a tag
	// its publisher moves on purpose, such as an image published
	// only as latest. Without it, a tag that names
	// another digest than when it was pinned fails the run, since it no longer
	// names what was reviewed; a new tag is an update as usual.
	// +optional
	MutableTags bool `json:"mutableTags,omitempty" yaml:"mutableTags,omitempty"`
}
