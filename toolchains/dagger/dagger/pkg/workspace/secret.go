// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/certificate/selfsigned"
)

// SecretName returns the name of the secret prefix and content name: prefix,
// then a digest of content, so values whose content differs never share a
// secret, and one value set twice in a run is one secret.
func SecretName(prefix string, content []byte) string {
	sum := sha256.Sum256(content)

	return prefix + "-" + hex.EncodeToString(sum[:8])
}

// Secret returns value as a Dagger secret named by SecretName.
func Secret(prefix string, content []byte, value string) *core.Secret {
	return core.SetSecret(SecretName(prefix, content), value)
}

// Certificate returns a self-signed certificate for host, valid for lifetime,
// as selfsigned.Certificate makes it, PEM encoded, and its private key as a
// secret named prefix and a digest of the certificate.
func Certificate(
	host string, lifetime time.Duration, prefix string,
) (cert string, key *core.Secret, err error) {
	certPEM, keyPEM, err := selfsigned.Certificate(host, lifetime)
	if err != nil {
		return "", nil, err
	}

	return string(certPEM), Secret(prefix, certPEM, string(keyPEM)), nil
}
