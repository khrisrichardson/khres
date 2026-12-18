// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package secret

import "testing"

func TestName(t *testing.T) {
	a := Name("zot-tls-key", []byte("a"))
	if a != Name("zot-tls-key", []byte("a")) {
		t.Error("the same content names two secrets")
	}

	if a == Name("zot-tls-key", []byte("b")) {
		t.Error("different content names one secret")
	}

	const want = "zot-tls-key-ca978112ca1bbdca"
	if a != want {
		t.Errorf("Name = %s, want %s", a, want)
	}
}
