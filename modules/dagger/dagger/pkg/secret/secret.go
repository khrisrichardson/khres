// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package secret names the Dagger secrets a run sets by what they hold, so
// values whose content differs never share a secret, and one value set twice
// in a run is one secret.
package secret

import (
	"crypto/sha256"
	"encoding/hex"

	"dagger.io/dagger/core"
)

// Name returns the name of the secret prefix and content name: prefix, then a
// digest of content.
func Name(prefix string, content []byte) string {
	sum := sha256.Sum256(content)

	return prefix + "-" + hex.EncodeToString(sum[:8])
}

// New returns value as a Dagger secret named by Name.
func New(prefix string, content []byte, value string) *core.Secret {
	return core.SetSecret(Name(prefix, content), value)
}
