// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto"
	"encoding/pem"
	"io"
	"log"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"

	"github.com/sigstore/sigstore/pkg/signature"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
)

// byHTTPS serves i's registry by https too, and returns the host it is at and its root.
func (i *signedImage) byHTTPS(t *testing.T) (host, root string) {
	t.Helper()

	plain, err := url.Parse("http://" + i.repo.RegistryStr())
	noError(t, err)

	server := httptest.NewUnstartedServer(httputil.NewSingleHostReverseProxy(plain))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)

	return strings.TrimPrefix(server.URL, "https://"), string(pem.EncodeToMemory(
		&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
}

// A signature is read from a registry whose certificate no usual authority signed with its
// root alone, in each form. Without it, or with one for another host, the image is not judged.
func TestVerifyImage_Root(t *testing.T) {
	key := newKey(t)

	verifier, err := signature.LoadVerifier(key.Public(), crypto.SHA256)
	noError(t, err)

	for _, form := range []string{formLegacy, formReferrer, formTag} {
		i := newImage(t)
		i.storeByKey(t, form, i.toSign(t, form), key)

		host, root := i.byHTTPS(t)
		image := strings.Replace(i.ref(), i.repo.RegistryStr(), host, 1)

		for named, trusts := range map[string]bool{host: true, "registry.example": false} {
			trusted, err := roots.Parse(map[string]string{named + "/ca.crt": root})
			noError(t, err)

			_, err = verifyImage(
				roots.With(t.Context(), trusted), image, publicKeyCheckOpts(verifier))
			if trusts {
				noError(t, err)
			} else if !unreachable(err) || !strings.Contains(err.Error(), "certificate") {
				t.Errorf("%s with a root for %s: %v; want its certificate refused", form, named, err)
			}
		}
	}
}
