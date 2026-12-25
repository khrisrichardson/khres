// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fleet

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/siderolabs/talos/pkg/machinery/config/configloader"
	"github.com/siderolabs/talos/pkg/machinery/config/types/security"
)

// imageKey is the key Talos names an image by, wherever its configuration
// holds one, as Kubernetes does in a pod.
const imageKey = "image"

// Images returns the images that contents, a node's rendered configuration,
// names, sorted: those of its documents, of the classic machine and cluster
// configuration, and of the static pods in either. It reads the fields Talos's
// own types name image, so it holds one a release adds, and it leaves out an
// image the configuration doesn't name, which Talos fills in by default. The
// images of manifests a node applies are Kubernetes' to pull by them, and an
// ImageVerificationConfig's are patterns, so it holds neither.
func Images(contents string) ([]string, error) {
	config, err := configloader.NewFromBytes([]byte(contents), configloader.WithNoValidation())
	if err != nil {
		return nil, fmt.Errorf("read the node's configuration: %w", err)
	}

	named := map[string]bool{}

	for _, document := range config.Documents() {
		if document.Kind() != security.ImageVerificationConfigKind {
			addImages(named, reflect.ValueOf(document))
		}
	}

	return slices.Sorted(maps.Keys(named)), nil
}

// addImages adds to named each image that v, a part of a node's configuration,
// names: a string at imageKey, in a struct by its yaml tag or in a map that
// holds any value, as a static pod is held.
func addImages(named map[string]bool, v reflect.Value) {
	switch kind := v.Kind(); {
	case kind == reflect.Pointer || kind == reflect.Interface:
		// The element of a nil one is no value, which holds nothing.
		addImages(named, v.Elem())
	case kind == reflect.Slice || kind == reflect.Array:
		for i := range v.Len() {
			addImages(named, v.Index(i))
		}
	case kind == reflect.Struct:
		for i := range v.NumField() {
			field := v.Type().Field(i)
			if !field.IsExported() {
				continue
			}

			key, _, _ := strings.Cut(field.Tag.Get("yaml"), ",")
			addImagesAt(named, key, v.Field(i))
		}
	case kind == reflect.Map && v.Type().Elem().Kind() != reflect.String:
		// A map of strings, such as a node's labels, holds a user's own keys.
		for entry := v.MapRange(); entry.Next(); {
			addImagesAt(named, entry.Key().String(), entry.Value())
		}
	}
}

// addImagesAt adds to named the image v is, when it is a string at imageKey,
// and what addImages finds in it otherwise.
func addImagesAt(named map[string]bool, key string, v reflect.Value) {
	if v.Kind() == reflect.Interface {
		v = v.Elem()
	}

	if key != imageKey || v.Kind() != reflect.String {
		addImages(named, v)

		return
	}

	if image := v.String(); image != "" {
		named[image] = true
	}
}
