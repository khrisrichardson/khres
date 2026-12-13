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
//go:embed apk-tools.alpinelinux.khres.dev_transformers.yaml
var TransformerCRD string

// +kubebuilder:object:root=true

// Transformer selects the version of an Alpine package and writes it into target resources.
type Transformer struct {
	metav1.TypeMeta   `json:",inline"  yaml:",inline"`
	metav1.ObjectMeta `json:"metadata" yaml:"metadata"`

	// Spec is the desired state of the transformer.
	// +optional
	Spec TransformerSpec `json:"spec,omitzero" yaml:"spec,omitempty"`
}

// TransformerSpec is the desired state of a Transformer.
type TransformerSpec struct {
	// ApkRepository is the package and repository to read versions from.
	// +optional
	ApkRepository *ApkRepository `json:"apkRepository,omitempty" yaml:"apkRepository,omitempty"`

	// GitRef is the name of a Git Transformer, or a Git repository URL, whose resolved
	// version is the highest version allowed.
	// +optional
	GitRef string `json:"gitRef,omitempty" yaml:"gitRef,omitempty"`

	// Filter limits which versions are candidates, by regular expression or exact match.
	// When unset, every version of the package is a candidate.
	// +optional
	Filter *version.Filter `json:"filter,omitempty" yaml:"filter,omitempty"`

	// Policy must be unset: the highest stable version wins by apk's own version
	// ordering, or the highest version when none is stable. apk versions such as
	// 1.1.1w-r1 are not SemVer, and no policy orders them as apk does, so filter and
	// gitRef narrow the candidates instead.
	// +optional
	Policy *version.Policy `json:"policy,omitempty" yaml:"policy,omitempty"`

	// Targets selects the resources to update, by group/version/kind, name, namespace, labels
	// or annotations. If empty, every resource is targeted.
	// +optional
	Targets []krm.TargetSelector `json:"targets,omitempty" yaml:"targets,omitempty"`

	// Paths lists the YAML fields to set to the selected version, in KRM path format.
	// +optional
	Paths []string `json:"paths,omitempty" yaml:"paths,omitempty"`
}
