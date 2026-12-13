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
//go:embed cli.cli.khres.dev_transformers.yaml
var TransformerCRD string

// +kubebuilder:object:root=true

// Transformer selects a release of a GitHub repository and writes the tag and digest of
// one of its assets into target resources.
type Transformer struct {
	metav1.TypeMeta   `json:",inline"  yaml:",inline"`
	metav1.ObjectMeta `json:"metadata" yaml:"metadata"`

	// Spec is the desired state of the transformer.
	// +optional
	Spec TransformerSpec `json:"spec,omitzero" yaml:"spec,omitempty"`
}

// TransformerSpec is the desired state of a Transformer.
type TransformerSpec struct {
	// GitHubRelease is the release asset to read versions of.
	// +optional
	GitHubRelease *GitHubRelease `json:"githubRelease,omitempty" yaml:"githubRelease,omitempty"`

	// Filter limits which release tags are candidates, by regular expression or exact
	// match. When unset, every published release whose asset has a digest is a candidate.
	// +optional
	Filter *version.Filter `json:"filter,omitempty" yaml:"filter,omitempty"`

	// Policy chooses the winning tag among the candidates. When unset, the highest SemVer
	// release that is neither a pre-release tag nor marked one on GitHub wins.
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
	// its publisher moves on purpose. Without it, a tag that names
	// another digest than when it was pinned fails the run, since it no longer
	// names what was reviewed; a new tag is an update as usual.
	// +optional
	MutableTags bool `json:"mutableTags,omitempty" yaml:"mutableTags,omitempty"`

	// Follows makes the pin the release that a file of a Git repository names at the
	// commit its pin resolves to, such as the CodeQL bundle that a codeql-action
	// release adopts. The pin then waits for the release-age floor only as the pin it
	// follows does.
	// +optional
	Follows *Follows `json:"follows,omitempty" yaml:"follows,omitempty"`
}

// Follows names the file whose value is the release a pin follows.
type Follows struct {
	// GitRef is the name of a Git Transformer, or a Git repository URL, whose resolved
	// commit the file is read at.
	GitRef string `json:"gitRef" yaml:"gitRef"`
	// File is the path of a JSON file in that repository.
	File string `json:"file" yaml:"file"`
	// Key is the top-level key of the file whose value is the release's tag.
	Key string `json:"key" yaml:"key"`
}
