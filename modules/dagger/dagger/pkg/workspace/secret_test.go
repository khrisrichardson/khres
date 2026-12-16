// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import "testing"

func TestSecretName(t *testing.T) {
	a := SecretName("zot-tls-key", []byte("a"))
	if a != SecretName("zot-tls-key", []byte("a")) {
		t.Error("the same content names two secrets")
	}

	if a == SecretName("zot-tls-key", []byte("b")) {
		t.Error("different content names one secret")
	}

	const want = "zot-tls-key-ca978112ca1bbdca"
	if a != want {
		t.Errorf("SecretName = %s, want %s", a, want)
	}
}
