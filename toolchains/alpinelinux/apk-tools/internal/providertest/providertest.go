// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package providertest serves a signed APK repository for tests, as httptest
// serves HTTP: Serve signs an index with a key of its own and returns a
// Repository, a provider.Lister that trusts that key alone, for a test to pass
// to transform.WithLister.
package providertest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/internal/provider"
)

const (
	// keyName is the file name the index gives its signing key.
	keyName = "providertest.rsa.pub"
	// keyBits is the size of the signing key, as APK keys are.
	keyBits = 2048
)

// Index returns an APKINDEX listing version of each of names.
func Index(version string, names ...string) string {
	var b strings.Builder
	for _, n := range names {
		b.WriteString("P:" + n + "\nV:" + version + "\nA:x86_64\n\n")
	}

	return b.String()
}

// Repository is a served APK repository: one signed index, for every branch,
// section and architecture.
type Repository struct {
	// URL is the server's; Wolfi's repository is URL/os, Alpine's URL/alpine.
	URL string
	// Keys are the keys that verify the index, by file name.
	Keys map[string][]byte

	mu       sync.Mutex
	requests []string
	listed   []string
	lister   provider.Lister
}

// Serve serves index, signed, for the rest of t.
func Serve(tb testing.TB, index string) *Repository {
	tb.Helper()

	return start(tb, index, false)
}

// ServeUntrusted serves index signed by a key the Repository does not trust,
// for the rest of t.
func ServeUntrusted(tb testing.TB, index string) *Repository {
	tb.Helper()

	return start(tb, index, true)
}

func start(tb testing.TB, index string, untrusted bool) *Repository {
	tb.Helper()
	signer, public := newKey(tb)

	body := signed(tb, signer, index)
	if untrusted {
		_, public = newKey(tb)
	}

	r := &Repository{Keys: map[string][]byte{keyName: public}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.requests = append(r.requests, req.URL.Path)
		r.mu.Unlock()

		if !strings.HasSuffix(req.URL.Path, "/APKINDEX.tar.gz") {
			http.NotFound(w, req)

			return
		}

		_, _ = w.Write(body)
	}))
	tb.Cleanup(srv.Close)
	r.URL = srv.URL
	r.lister = provider.NewRemoteLister(r.URL+"/os", r.URL+"/alpine", r.Keys)

	return r
}

// List lists cfg's package from the served index, and records its name.
func (r *Repository) List(
	ctx context.Context, cfg *v1alpha1.ApkRepository,
) ([]*provider.ApkMetadata, error) {
	r.mu.Lock()
	r.listed = append(r.listed, cfg.Name)
	r.mu.Unlock()

	return r.lister.List(ctx, cfg)
}

// Listed returns the names of the packages listed, in order.
func (r *Repository) Listed() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.listed...)
}

// Requests returns the paths the server was asked for, in order.
func (r *Repository) Requests() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.requests...)
}

// newKey returns a new RSA key and its public half as an APK key file holds it.
func newKey(tb testing.TB) (key *rsa.PrivateKey, public []byte) {
	tb.Helper()

	key, err := rsa.GenerateKey(rand.Reader, keyBits)
	if err != nil {
		tb.Fatal(err)
	}

	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		tb.Fatal(err)
	}

	return key, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

// signed returns index as a signed APKINDEX.tar.gz, as APK lays one out: a
// gzip stream holding the signature, as a tar archive with no end, followed by
// the gzip stream it signs, which holds the index.
func signed(tb testing.TB, key *rsa.PrivateKey, index string) []byte {
	tb.Helper()

	var data bytes.Buffer
	writeTar(tb, &data, "APKINDEX", []byte(index), true)
	digest := sha256.Sum256(data.Bytes())

	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		tb.Fatal(err)
	}

	var out bytes.Buffer
	writeTar(tb, &out, ".SIGN.RSA256."+keyName, sig, false)
	out.Write(data.Bytes())

	return out.Bytes()
}

// writeTar writes one file as a gzip-compressed tar archive, with its end only
// when closed is true.
func writeTar(tb testing.TB, w *bytes.Buffer, name string, contents []byte, closed bool) {
	tb.Helper()

	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)

	h := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(contents))}
	if err := tw.WriteHeader(h); err != nil {
		tb.Fatal(err)
	}

	if _, err := tw.Write(contents); err != nil {
		tb.Fatal(err)
	}

	finish := tw.Flush
	if closed {
		finish = tw.Close
	}

	if err := finish(); err != nil {
		tb.Fatal(err)
	}

	if err := gz.Close(); err != nil {
		tb.Fatal(err)
	}
}
