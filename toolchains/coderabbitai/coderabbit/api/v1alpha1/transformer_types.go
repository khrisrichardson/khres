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
//go:embed coderabbit.coderabbitai.khres.dev_transformers.yaml
var TransformerCRD string

// +kubebuilder:object:root=true

// Transformer selects a release of the CodeRabbit CLI and writes its version and
// the digest of one of its archives into target resources.
type Transformer struct {
	metav1.TypeMeta   `json:",inline"  yaml:",inline"`
	metav1.ObjectMeta `json:"metadata" yaml:"metadata"`

	// Spec is the desired state of the transformer.
	// +optional
	Spec TransformerSpec `json:"spec,omitzero" yaml:"spec,omitempty"`
}

// TransformerSpec is the desired state of a Transformer.
type TransformerSpec struct {
	// Release is the release archive to read versions of. CodeRabbit names only
	// its newest release, so it is the one candidate.
	// +optional
	Release *Release `json:"release,omitempty" yaml:"release,omitempty"`

	// Filter limits which versions are candidates, by regular expression or exact
	// match. When unset, the newest release is the candidate.
	// +optional
	Filter *version.Filter `json:"filter,omitempty" yaml:"filter,omitempty"`

	// Policy chooses the winning version among the candidates. When unset, the
	// highest SemVer release that is no pre-release wins.
	// +optional
	Policy *version.Policy `json:"policy,omitempty" yaml:"policy,omitempty"`

	// Targets selects the resources to update, by group/version/kind, name, namespace, labels
	// or annotations. If empty, every resource is targeted.
	// +optional
	Targets []krm.TargetSelector `json:"targets,omitempty" yaml:"targets,omitempty"`

	// Paths lists the YAML fields to set to the selected version and digest, in KRM path format.
	// +optional
	Paths []string `json:"paths,omitempty" yaml:"paths,omitempty"`

	// MutableTags lets a pinned version name another digest than the one pinned,
	// for a release its publisher replaces on purpose. Without it, a version that
	// names another digest than when it was pinned fails the run, since it no
	// longer names what was reviewed; a new version is an update as usual.
	// +optional
	MutableTags bool `json:"mutableTags,omitempty" yaml:"mutableTags,omitempty"`
}
