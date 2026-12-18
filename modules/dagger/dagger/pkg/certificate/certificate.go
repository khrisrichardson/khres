// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package certificate makes the TLS certificates a run serves with, as Dagger
// values: each signs itself, so a client trusts the one certificate it is
// handed and nothing else, and none outlives the run it was made for.
package certificate

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"time"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/secret"
)

// SelfSigned returns a self-signed certificate for host, valid for lifetime,
// as issue makes it, PEM encoded, and its private key as a secret named
// prefix and a digest of the certificate.
func SelfSigned(
	host string, lifetime time.Duration, prefix string,
) (cert string, key *core.Secret, err error) {
	certPEM, keyPEM, err := issue(host, lifetime)
	if err != nil {
		return "", nil, err
	}

	return string(certPEM), secret.New(prefix, certPEM, string(keyPEM)), nil
}

// serialBits sizes a certificate's random serial, the most RFC 5280's 20
// octets hold as a positive number.
const serialBits = 159

// issue returns a self-signed ECDSA P-256 certificate for host, valid
// for lifetime from an hour ago, so a clock a little behind accepts it, and its
// private key, both PEM encoded. The certificate is its own authority: a
// client that trusts it verifies the server that presents it.
func issue(host string, lifetime time.Duration) (cert, key []byte, err error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate TLS key: %w", err)
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), serialBits))
	if err != nil {
		return nil, nil, fmt.Errorf("generate serial: %w", err)
	}

	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: host},
		DNSNames:              []string{host},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(lifetime),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return nil, nil, fmt.Errorf("create certificate: %w", err)
	}

	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal TLS key: %w", err)
	}

	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), nil
}
