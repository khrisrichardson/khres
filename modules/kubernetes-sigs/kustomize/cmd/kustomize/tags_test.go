// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	imgname "github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

// TestReleaseTag checks that only a release version is a release tag.
func TestReleaseTag(t *testing.T) {
	for tag, want := range map[string]bool{
		"v0.2.0": true, "v10.0.12": true,
		"v1.0.0-rc.1": false, "1h": false, "latest": false, "v1.2": false,
		"1cdfc5b73e43b5ad3caa4724e096922e74016cfb": false,
	} {
		if got := releaseTag.MatchString(tag); got != want {
			t.Errorf("releaseTag.MatchString(%q) = %v, want %v", tag, got, want)
		}
	}
}

// TestWriteOnce checks that a tag naming nothing is pushed, one naming the
// image already is not, and one naming another image fails.
func TestWriteOnce(t *testing.T) {
	const (
		a = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		b = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)

	tag, err := imgname.NewTag("ghcr.io/o/khres-git-git:v0.2.0")
	if err != nil {
		t.Fatal(err)
	}

	if ref, err := writeOnce(tag, "", a); ref != "" || err != nil {
		t.Errorf("writeOnce(none) = %q, %v, want a push", ref, err)
	}

	if ref, err := writeOnce(tag, a, a); ref != "ghcr.io/o/khres-git-git@"+a || err != nil {
		t.Errorf("writeOnce(same) = %q, %v, want the image by digest", ref, err)
	}

	if _, err := writeOnce(tag, b, a); err == nil {
		t.Error("writeOnce(another) succeeded, want a failure")
	}
}

// TestCandidateTag checks that an image is published first under the build's
// version, a valid tag that is no release tag.
func TestCandidateTag(t *testing.T) {
	for _, c := range []struct{ version, want string }{
		{"v0.0.0-20261216120000-1cdfc5b73e43", "v0.0.0-20261216120000-1cdfc5b73e43"},
		{"v1.2.3+incompatible", "v1.2.3-incompatible"},
		{"", "v0.2.0-candidate"},
		{"v0.2.0", "v0.2.0-candidate"},
	} {
		got := candidateTag("v0.2.0", c.version)
		if got != c.want {
			t.Errorf("candidateTag(v0.2.0, %q) = %q, want %q", c.version, got, c.want)
		}

		if _, err := imgname.NewTag("ghcr.io/o/khres-git-git:" + got); err != nil {
			t.Errorf("candidateTag(v0.2.0, %q) = %q, not a tag: %v", c.version, got, err)
		}
	}
}

// basicChallenge serves reg to user and password only, and challenges any
// other request for Basic credentials, as zot with htpasswd does.
func basicChallenge(reg http.Handler, user, password string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != user || p != password {
			w.Header().Set("WWW-Authenticate", `Basic realm="registry"`)
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		reg.ServeHTTP(w, r)
	})
}

// bearerChallenge serves reg to holders of a token its /token realm gives
// user and password, and challenges any other request for that token.
func bearerChallenge(reg http.Handler, user, password string) http.Handler {
	const token = "t0ken"

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			if u, p, ok := r.BasicAuth(); !ok || u != user || p != password {
				w.WriteHeader(http.StatusUnauthorized)

				return
			}

			if err := json.NewEncoder(w).Encode(map[string]string{"token": token}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}

			return
		}

		if r.Header.Get("Authorization") != "Bearer "+token {
			w.Header().Set("WWW-Authenticate",
				`Bearer realm="http://`+r.Host+`/token",service="registry"`)
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		reg.ServeHTTP(w, r)
	})
}

// TestTagged checks that a tag's digest is read from a registry that
// challenges for Basic credentials and one that challenges for a Bearer
// token, that a tag naming nothing reads as "", and that wrong credentials
// fail.
func TestTagged(t *testing.T) {
	const user, password = "u", "p"

	for name, challenge := range map[string]func(http.Handler, string, string) http.Handler{
		"basic": basicChallenge, "bearer": bearerChallenge,
	} {
		t.Run(name, func(t *testing.T) {
			reg := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
			srv := httptest.NewServer(challenge(reg, user, password))

			defer srv.Close()

			auth := &authn.Basic{Username: user, Password: password}
			host := strings.TrimPrefix(srv.URL, "http://")

			img, err := random.Image(64, 1)
			if err != nil {
				t.Fatal(err)
			}

			tag, err := imgname.NewTag(host + "/o/f:v0.2.0")
			if err != nil {
				t.Fatal(err)
			}

			err = remote.Write(tag, img, remote.WithAuth(auth))
			if err != nil {
				t.Fatal(err)
			}

			want, err := img.Digest()
			if err != nil {
				t.Fatal(err)
			}

			if got, err := tagged(t.Context(), tag, auth); got != want.String() || err != nil {
				t.Errorf("tagged(%s) = %q, %v, want %s", tag, got, err, want)
			}

			free := tag.Context().Tag("v0.3.0")
			if got, err := tagged(t.Context(), free, auth); got != "" || err != nil {
				t.Errorf("tagged(%s) = %q, %v, want none", free, got, err)
			}

			wrong := &authn.Basic{Username: user, Password: password + password}
			if got, err := tagged(t.Context(), tag, wrong); err == nil {
				t.Errorf("tagged(%s) with a wrong password = %q, want a failure", tag, got)
			}
		})
	}
}
