// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

// GitRepository is the Git repository to read versions from.
type GitRepository struct {
	// URL is the repository address, using the http, https, git, ssh or file scheme. The
	// default is the name of the Transformer.
	// +kubebuilder:validation:Pattern=`^(https?|git|ssh|file)://.*$`
	// +optional
	URL string `json:"url,omitempty" yaml:"url,omitempty"`

	// Ref selects the kind of reference to track and, optionally, a fixed name.
	// +optional
	Ref *GitRef `json:"ref,omitempty" yaml:"ref,omitempty"`
}

// GitRef selects the kind of Git reference to track and, optionally, a fixed name.
type GitRef struct {
	// Type is the kind of reference to track: branch, commit or tag. The default is tag.
	// +kubebuilder:validation:Enum=branch;commit;tag
	// +optional
	Type string `json:"type,omitempty" yaml:"type,omitempty"`

	// Name is the branch name, tag name or commit hash to pin to, whatever the filter and
	// policy. If empty, the policy chooses the version.
	// +optional
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
}
