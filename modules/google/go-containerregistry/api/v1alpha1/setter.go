// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import "github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/image"

// SplitSetter is image.SplitSetter.
func SplitSetter(setter string) (name, suffix string) { return image.SplitSetter(setter) }

// PinnedRef is image.PinnedRef.
func PinnedRef(setter, value string) (name, ref string) { return image.PinnedRef(setter, value) }
