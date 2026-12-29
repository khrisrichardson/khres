// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/image"
)

// The names this package keeps for package image's answer as they do there.
func TestSetterNames(t *testing.T) {
	const (
		setter = imageDistrolessBase + v1alpha1.SuffixTagDigest
		value  = tagLatest + "@sha256:aa"
	)

	name, suffix := v1alpha1.SplitSetter(setter)
	if name != imageDistrolessBase || suffix != image.SuffixTagDigest {
		t.Errorf("SplitSetter(%q) = %q, %q", setter, name, suffix)
	}

	name, ref := v1alpha1.PinnedRef(setter, value)
	if name != imageDistrolessBase || ref != imageDistrolessBase+":"+value {
		t.Errorf("PinnedRef(%q, %q) = %q, %q", setter, value, name, ref)
	}
}
