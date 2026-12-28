// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cbom

import (
	"slices"
	"testing"

	cdx "github.com/CycloneDX/cyclonedx-go"
)

// primitives16 are the algorithm primitives CycloneDX 1.6 defines, the
// SpecVersion the CBOMs are written in; a validator refuses any other.
var primitives16 = []cdx.CryptoPrimitive{
	"drbg", "mac", "block-cipher", "stream-cipher", "signature", "hash", "pke", "xof",
	"kdf", "key-agree", "kem", "ae", "combiner", "other", "unknown",
}

// Every rule names its algorithms by a primitive the CBOM's version defines.
func TestPrimitivesInSpec(t *testing.T) {
	if SpecVersion != cdx.SpecVersion1_6 {
		t.Fatalf("SpecVersion moved: update primitives16 to its schema's enum")
	}

	for _, r := range rules {
		for _, a := range r.assets {
			if a.primitive != "" && !slices.Contains(primitives16, a.primitive) {
				t.Errorf("%s: %s has primitive %q, which CycloneDX 1.6 lacks", r.pkg, a.name, a.primitive)
			}
		}
	}
}
