// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"reflect"
	"testing"
)

func TestGetMetadataSetterSuffixes(t *testing.T) {
	m := &OciMetadata{Tag: tag3238, Digest: testDigest, Name: testImage}

	want := map[string]string{
		"@digest":          testDigest,
		":tag":             tag3238,
		":tag@digest":      "3.23.8@" + testDigest,
		"?name":            testImage,
		"?name:tag":        testImage + ":3.23.8",
		"?name@digest":     testImage + "@" + testDigest,
		"?name:tag@digest": testImage + ":3.23.8@" + testDigest,
	}
	if got := m.GetMetadata(); !reflect.DeepEqual(got, want) {
		t.Errorf("GetMetadata() = %v, want %v", got, want)
	}
}

// Each annotation read from the manifest is a setter suffix of its own.
func TestGetMetadataAnnotations(t *testing.T) {
	m := &OciMetadata{
		Tag: tag3238, Digest: testDigest, Name: testImage,
		Annotations: map[string]string{revisionKey: "abc123"},
	}

	got := m.GetMetadata()
	if got["?annotation/"+revisionKey] != "abc123" || len(got) != 8 {
		t.Errorf("GetMetadata() = %v, want the seven fixed suffixes and the annotation", got)
	}
}
