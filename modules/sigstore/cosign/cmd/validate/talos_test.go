// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/sigstore/sigstore/pkg/signature"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/login"
)

// signedImage is an image in a registry of a test's own.
type signedImage struct {
	repo   name.Repository
	digest ggcrv1.Hash
	// refused is what a request's path holds when the registry refuses it.
	refused string
	// referrers answers for the image's referrers when it is not "".
	referrers string
	// opensWith is what the registry wants of reader, once it is not "".
	opensWith string
}

// reader is the user of a registry that wants a login.
const reader = "reader"

// newImage pushes an unsigned image of two platforms to a new registry.
func newImage(t *testing.T) *signedImage {
	t.Helper()

	i := &signedImage{}
	served := registry.New(registry.Logger(log.New(io.Discard, "", 0)),
		registry.WithReferrersSupport(true))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, password, _ := r.BasicAuth(); i.opensWith != "" &&
			(user != reader || password != i.opensWith) {
			w.Header().Set("WWW-Authenticate", `Basic realm="private"`)
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		if i.refused != "" && strings.Contains(r.URL.Path, i.refused) {
			w.WriteHeader(http.StatusForbidden)

			return
		}

		if i.referrers != "" && strings.Contains(r.URL.Path, referrersOf(nil, nil)) {
			w.Header().Set("Content-Type", string(types.OCIImageIndex))

			if _, err := io.WriteString(w, i.referrers); err != nil {
				t.Error(err)
			}

			return
		}

		served.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	repo, err := name.NewRepository(strings.TrimPrefix(server.URL, "http://") + "/o/x")
	if err != nil {
		t.Fatal(err)
	}

	index, err := random.Index(1, 1, 2)
	if err != nil {
		t.Fatal(err)
	}

	if i.digest, err = index.Digest(); err != nil {
		t.Fatal(err)
	}

	i.repo = repo
	if err := remote.WriteIndex(repo.Tag("v1"), index); err != nil {
		t.Fatal(err)
	}

	return i
}

// ref is the image as a pin names it.
func (i *signedImage) ref() string {
	return i.repo.Name() + ":v1@" + i.digest.String()
}

// tag is the tag of what is stored beside the image, by its suffix.
func (i *signedImage) tag(suffix string) name.Tag {
	return i.repo.Tag(strings.ReplaceAll(i.digest.String(), ":", "-") + suffix)
}

// simpleSigning is the type of a legacy signature's payload.
const simpleSigning = "application/vnd.dev.cosign.simplesigning.v1+json"

// payload is the nth of the payloads a legacy signature of the image signs.
func (i *signedImage) payload(n int) []byte {
	return fmt.Appendf(nil, `{"critical":{"identity":{"docker-reference":%q},"image":`+
		`{"docker-manifest-digest":%q},"type":"cosign container image signature"},`+
		`"optional":{"n":"%d"}}`, i.repo.Name(), i.digest, n)
}

// refer stores bundle at tag as a referrer of the image.
func (i *signedImage) refer(tag string, bundle ggcrv1.Image) error {
	of, ok := mutate.Subject(bundle,
		ggcrv1.Descriptor{MediaType: types.OCIImageIndex, Digest: i.digest}).(ggcrv1.Image)
	if !ok {
		return errors.New("no image")
	}

	if err := remote.Write(i.repo.Tag(tag), of); err != nil {
		return fmt.Errorf("store %s: %w", tag, err)
	}

	return nil
}

// sign signs the image with each key as cosign's legacy format does, and
// returns the digest of each signature's payload.
func (i *signedImage) sign(t *testing.T, keys ...*ecdsa.PrivateKey) []string {
	t.Helper()

	img := mutate.MediaType(empty.Image, types.OCIManifestSchema1)
	payloads := make([]string, len(keys))

	for n, key := range keys {
		payload := i.payload(n)

		signer, err := signature.LoadECDSASignerVerifier(key, crypto.SHA256)
		if err != nil {
			t.Fatal(err)
		}

		signed, err := signer.SignMessage(strings.NewReader(string(payload)))
		if err != nil {
			t.Fatal(err)
		}

		layer := static.NewLayer(payload, simpleSigning)

		digest, err := layer.Digest()
		if err != nil {
			t.Fatal(err)
		}

		payloads[n] = digest.String()

		if img, err = mutate.Append(img, mutate.Addendum{
			Layer: layer,
			Annotations: map[string]string{
				signatureAnnotationKey: base64.StdEncoding.EncodeToString(signed),
			},
		}); err != nil {
			t.Fatal(err)
		}
	}

	if err := remote.Write(i.tag(".sig"), img); err != nil {
		t.Fatal(err)
	}

	return payloads
}

// newKey returns a signing key.
func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return key
}

// An image is rejected when its registry says all there is and no signature
// verifies. When the registry refuses any part of that, the image could not be
// verified, which is neither, unless a signature that could be read verifies.
func TestVerifyImage(t *testing.T) {
	const (
		accepted   = "accepted"
		rejected   = "rejected"
		unverified = "could not be verified"
	)

	key, other := newKey(t), newKey(t)

	verifier, err := signature.LoadVerifier(key.Public(), crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}

	for what, tc := range map[string]struct {
		keys []*ecdsa.PrivateKey
		// refuse returns what the registry refuses.
		refuse func(i *signedImage, payloads []string) string
		want   string
	}{
		"unsigned":          {want: rejected},
		"signed":            {keys: []*ecdsa.PrivateKey{key}, want: accepted},
		"signed by another": {keys: []*ecdsa.PrivateKey{other}, want: rejected},
		"signed by both":    {keys: []*ecdsa.PrivateKey{other, key}, want: accepted},
		"referrers refused": {refuse: referrersOf, want: unverified},
		"signed all the same": {
			keys: []*ecdsa.PrivateKey{key}, refuse: referrersOf, want: accepted,
		},
		"signature refused": {
			keys:   []*ecdsa.PrivateKey{key},
			refuse: func(i *signedImage, _ []string) string { return i.tag(".sig").TagStr() },
			want:   unverified,
		},
		"first of two refused": {
			keys:   []*ecdsa.PrivateKey{key, other},
			refuse: func(_ *signedImage, payloads []string) string { return payloads[0] },
			want:   unverified,
		},
		"registry refused": {
			refuse: func(*signedImage, []string) string { return "/v2/" }, want: unverified,
		},
	} {
		t.Run(what, func(t *testing.T) {
			i := newImage(t)

			var payloads []string
			if len(tc.keys) > 0 {
				payloads = i.sign(t, tc.keys...)
			}

			if tc.refuse != nil {
				i.refused = tc.refuse(i, payloads)
			}

			how, err := verifyImage(t.Context(), i.ref(), publicKeyCheckOpts(verifier))

			got := accepted
			if reason, failed := rejection(err); failed != nil {
				got = unverified
			} else if reason != "" {
				got = rejected
			}

			if got != tc.want || (how != "") != (got == accepted) {
				t.Errorf("verifyImage() = %q, %v, %s; want %s", how, err, got, tc.want)
			}
		})
	}
}

// referrersOf is the path a registry lists an image's referrers at.
func referrersOf(*signedImage, []string) string { return "/referrers/" }

// bundleType is the type of a Sigstore bundle, as a layer and as an artifact.
const bundleType = sigstoreBundleMediaTypePrefix + ".v0.3+json"

// newBundle returns an image that stores each of contents as a Sigstore bundle.
// None is one, so each that is read is rejected.
func newBundle(t *testing.T, contents ...string) ggcrv1.Image {
	t.Helper()

	img := mutate.ConfigMediaType(
		mutate.MediaType(empty.Image, types.OCIManifestSchema1), bundleType)

	for _, c := range contents {
		var err error
		if img, err = mutate.AppendLayers(img, static.NewLayer([]byte(c), bundleType)); err != nil {
			t.Fatal(err)
		}
	}

	return img
}

// digestOf returns the digest of what is stored in a registry.
func digestOf(t *testing.T, stored interface{ Digest() (ggcrv1.Hash, error) }) string {
	t.Helper()

	digest, err := stored.Digest()
	if err != nil {
		t.Fatal(err)
	}

	return digest.String()
}

// A bundle that could not be read is not one that is absent or invalid, wherever
// it is stored and whichever bundles beside it were read.
func TestVerifyImageUnreadBundle(t *testing.T) {
	first, second := newBundle(t, "first"), newBundle(t, "second")
	digests := []string{digestOf(t, first), digestOf(t, second)}

	both := newBundle(t, "first", "second")

	layers, err := both.Layers()
	if err != nil {
		t.Fatal(err)
	}

	for what, tc := range map[string]struct {
		store  func(i *signedImage) error
		refuse []string
	}{
		"an index at the bundle tag": {
			store: func(i *signedImage) error {
				return remote.WriteIndex(i.tag(""), mutate.AppendManifests(
					mutate.IndexMediaType(empty.Index, types.OCIImageIndex),
					mutate.IndexAddendum{Add: first}, mutate.IndexAddendum{Add: second}))
			},
			refuse: append([]string{referrersOf(nil, nil)}, digests...),
		},
		"an index of one": {
			store: func(i *signedImage) error {
				return remote.WriteIndex(i.tag(""), mutate.AppendManifests(
					mutate.IndexMediaType(empty.Index, types.OCIImageIndex),
					mutate.IndexAddendum{Add: first}))
			},
			refuse: digests[:1],
		},
		"a manifest at the bundle tag": {
			store:  func(i *signedImage) error { return remote.Write(i.tag(""), both) },
			refuse: []string{digestOf(t, layers[0]), digestOf(t, layers[1])},
		},
		"referrers": {
			store: func(i *signedImage) error {
				return errors.Join(i.refer("bundle-0", first), i.refer("bundle-1", second))
			},
			// The blobs, since a manifest's digest depends on the image's.
			refuse: []string{digestOf(t, layers[0]), digestOf(t, layers[1])},
		},
	} {
		t.Run(what, func(t *testing.T) {
			i := newImage(t)
			if err := tc.store(i); err != nil {
				t.Fatal(err)
			}

			verify := func() error {
				_, err := verifyImage(t.Context(), i.ref(), checkOpts{})

				return err
			}

			if err := verify(); err == nil || unreachable(err) ||
				!strings.Contains(err.Error(), "no valid bundle") {
				t.Errorf("verifyImage() = %v; want the bundles rejected when each is read", err)
			}

			for _, i.refused = range tc.refuse {
				if err := verify(); !unreachable(err) {
					t.Errorf("verifyImage() without %s = %v; want it unverified", i.refused, err)
				}
			}
		})
	}
}

// An image that does not exist is rejected, as is one no rule governs.
func TestRejection(t *testing.T) {
	i := newImage(t)

	_, err := verifyImage(t.Context(), i.repo.Name()+":v1@"+talosDigest, checkOpts{})
	if reason, failed := rejection(err); reason == "" || failed != nil {
		t.Errorf("rejection(no such image) = %q, %v; want a reason", reason, failed)
	}

	err = newVerifier().pinnedRef(t.Context(), nil, talosImage, talosRef)
	if reason, failed := rejection(err); !strings.Contains(reason, "add one") || failed != nil {
		t.Errorf("rejection(no rule) = %q, %v; want what to add", reason, failed)
	}

	if reason, failed := rejection(nil); reason != "" || failed != nil {
		t.Errorf("rejection(nil) = %q, %v; want neither", reason, failed)
	}
}

// The signature of an image whose registry wants a login is read with the login the context
// has, and one that the registry refuses leaves the image neither accepted nor rejected. So
// does a registry that serves http alone, which the login is not sent to.
func TestVerifyImageLogsIn(t *testing.T) {
	i := newImage(t)
	i.opensWith = "opens"

	host, root := i.byHTTPS(t)
	image := strings.Replace(i.ref(), i.repo.RegistryStr(), host, 1)

	trusted, err := roots.Parse(map[string]string{host + "/ca.crt": root})
	if err != nil {
		t.Fatal(err)
	}

	with := func(ctx context.Context, registry, password string) context.Context {
		logins, parseErr := login.Parse(fmt.Sprintf(`{"auths":{%q:{"auth":%q}}}`, registry,
			base64.StdEncoding.EncodeToString([]byte(reader+":"+password))))
		if parseErr != nil {
			t.Fatal(parseErr)
		}

		return login.With(ctx, logins)
	}

	for password, opens := range map[string]bool{"": false, "wrong": false, i.opensWith: true} {
		ctx := roots.With(t.Context(), trusted)
		if password != "" {
			ctx = with(ctx, host, password)
		}

		// The image is unsigned, which only one who may read it can tell.
		_, readErr := verifyImage(ctx, image, checkOpts{})
		if readErr == nil || unreachable(readErr) == opens {
			t.Errorf("verifyImage() with the password %q = %v; want it read: %t",
				password, readErr, opens)
		}
	}

	_, err = verifyImage(with(t.Context(), i.repo.RegistryStr(), i.opensWith), i.ref(), checkOpts{})
	if !unreachable(err) || !strings.Contains(err.Error(), "https alone") {
		t.Errorf("verifyImage() by http with a login = %v; want nothing sent", err)
	}
}
