// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/modules/git/git/pkg/credentials"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
)

// certified returns the host of a server that answers with h, and its certificate, which no
// usual authority signed.
func certified(t *testing.T, h http.HandlerFunc) (host, root string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour), IsCA: true,
		BasicConstraintsValid: true, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		DNSNames: []string{"localhost"},
	}

	signed, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewUnstartedServer(h)
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.TLS = &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{signed}, PrivateKey: key}},
		MinVersion:   tls.VersionTLS12,
	}
	server.StartTLS()
	t.Cleanup(server.Close)

	return strings.TrimPrefix(server.URL, "https://"), string(pem.EncodeToMemory(
		&pem.Block{Type: "CERTIFICATE", Bytes: signed}))
}

// A registry whose tokens are from another host is read when that host has a root of its own,
// and otherwise the reason names that host.
func TestRoots_TokenHost(t *testing.T) {
	const digest = "sha256:" + plantedChecksum

	tokens, tokensRoot := certified(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"token":"issued"}`)
	})
	tokens = strings.Replace(tokens, "127.0.0.1", "localhost", 1)

	registry, registryRoot := certified(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer issued" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="https://`+tokens+`/token",service="r"`)
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		w.Header().Set("Docker-Content-Digest", digest)
		w.Header().Set("Content-Type", "application/vnd.oci.image.index.v1+json")
		w.Header().Set("Content-Length", "2")
	})

	files := map[string]string{registry + "/ca.crt": registryRoot}

	for _, both := range []bool{false, true} {
		if both {
			files[tokens+"/ca.crt"] = tokensRoot
		}

		trusted, err := roots.Parse(files)
		if err != nil {
			t.Fatal(err)
		}

		got, ok, err := imageDigest(roots.With(t.Context(), trusted), registry+"/o/x", "v1")

		switch {
		case both && (got != digest || !ok || err != nil):
			t.Errorf("with both roots: %q, %t, %v; want %s", got, ok, err, digest)
		case !both && (err == nil || !strings.Contains(err.Error(), tokens+"/token") ||
			!strings.Contains(err.Error(), "certificate")):
			t.Errorf("without that of %s: %v; want its certificate refused", tokens, err)
		}
	}
}

// The host of a root is unused when it is neither a registry that was asked nor the one that
// issues the tokens of one. A registry is asked where its tokens are from only when it has
// images and such a host is left.
func TestUnusedRoots(t *testing.T) {
	const tokens, stray = "tokens.example", "stray.example:5000"

	asked := 0
	registry, root := certified(t, func(w http.ResponseWriter, _ *http.Request) {
		asked++

		w.Header().Set("WWW-Authenticate", `Bearer realm="https://`+tokens+`/token",service="r"`)
		w.WriteHeader(http.StatusUnauthorized)
	})

	for name, tt := range map[string]struct {
		hosts  []string
		images bool
		unused []string
		asked  int
	}{
		"the registry alone":   {[]string{registry}, true, nil, 0},
		"with its token host":  {[]string{registry, tokens}, true, nil, 1},
		"with another":         {[]string{registry, stray, tokens}, true, []string{stray}, 1},
		"a registry of no one": {[]string{registry, tokens}, false, []string{tokens}, 0},
	} {
		files := map[string]string{}
		for _, host := range tt.hosts {
			files[host+"/ca.crt"] = root
		}

		trusted, err := roots.Parse(files)
		if err != nil {
			t.Fatal(err)
		}

		asked = 0

		got := unusedRoots(roots.With(t.Context(), trusted), map[string]bool{registry: tt.images})
		if !slices.Equal(got, tt.unused) || asked != tt.asked {
			t.Errorf("%s: unused = %q after %d requests; want %q after %d",
				name, got, asked, tt.unused, tt.asked)
		}
	}

	if got := unusedRoots(t.Context(), map[string]bool{registry: true}); got != nil || asked > 1 {
		t.Errorf("unused of none = %q after %d requests", got, asked)
	}
}

// Apply reads an image's digest from a registry whose certificate no usual authority signed
// with its root alone. A Git server's is refused with a root for its host too, as git refuses
// it.
func TestRoots(t *testing.T) {
	const digest = "sha256:" + plantedChecksum

	host, root := certified(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/team/") {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		if strings.HasPrefix(r.URL.Path, "/v2/o/x/") {
			w.Header().Set("Docker-Content-Digest", digest)
			w.Header().Set("Content-Type", "application/vnd.oci.image.index.v1+json")
			w.Header().Set("Content-Length", "2")
		}
	})

	trusted, err := roots.Parse(map[string]string{host + "/ca.crt": root})
	if err != nil {
		t.Fatal(err)
	}

	ctx := roots.With(t.Context(), trusted)

	got, ok, err := imageDigest(ctx, host+"/o/x", "v1")
	if got != digest || !ok || err != nil {
		t.Errorf("imageDigest = %q, %t, %v; want %s", got, ok, err, digest)
	}

	refused := func(what string, err error) {
		t.Helper()

		if err == nil || !strings.Contains(err.Error(), "certificate") {
			t.Errorf("%s: %v; want the certificate refused", what, err)
		}
	}

	_, _, err = imageDigest(t.Context(), host+"/o/x", "v1")
	refused("imageDigest with no root", err)

	client := &http.Client{Transport: roots.Transport{}}

	// It has not said that it wants a login to anyone who refuses its certificate.
	if err = refusalOf(ctx, client, "https://"+host+"/team/x"); err != nil {
		t.Errorf("refusalOf = %v, want none", err)
	}

	logins, err := credentials.Parse("https://reader:planted@" + host)
	if err != nil {
		t.Fatal(err)
	}

	l := &gitLogins{
		Logins: logins, client: client,
		wanted: map[string]func() (bool, error){},
	}

	_, _, err = l.wants(ctx, "https://"+host+"/o/x")
	refused("a Git repository", err)
}
