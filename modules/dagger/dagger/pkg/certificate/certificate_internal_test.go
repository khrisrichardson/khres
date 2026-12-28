// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package certificate

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A client that trusts the certificate reaches a server presenting it under
// its host, and one that does not is refused.
func TestSelfSigned(t *testing.T) {
	const host = "registry"

	cert, key, err := issue(host, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	pair, err := tls.X509KeyPair(cert, key)
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS13}

	srv.StartTLS()
	defer srv.Close()

	addr := srv.Listener.Addr().String()
	dial := func(roots *x509.CertPool) error {
		client := &http.Client{Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS13},
			DialContext:     (&net.Dialer{}).DialContext,
		}}

		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+addr, http.NoBody)
		if err != nil {
			return fmt.Errorf("prepare the request: %w", err)
		}

		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}

		return err
	}

	trusted := x509.NewCertPool()
	if !trusted.AppendCertsFromPEM(cert) {
		t.Fatal("certificate does not parse")
	}

	if err := dial(trusted); err != nil {
		t.Errorf("trusting client: %v", err)
	}

	if err := dial(x509.NewCertPool()); err == nil {
		t.Error("a client trusting nothing reached the server")
	}
}
