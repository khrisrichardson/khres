// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tags_test

import (
	"errors"
	"io"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"go.uber.org/goleak"

	"dagger/validate/release/tags"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

// serve returns the address of handler, served until t ends.
func serve(t *testing.T, handler http.Handler) string {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return server.URL
}

// quiet returns an empty registry that logs no request.
func quiet() http.Handler {
	return registry.New(
		registry.WithReferrersSupport(true), registry.Logger(log.New(io.Discard, "", 0)))
}

// An annotated tag is an object of its own, and what counts is the commit it is of.
func TestTagged(t *testing.T) {
	t.Parallel()

	object := strings.Repeat("d", len(commitA))

	got, err := tags.Tagged(t.Context(), serve(t, tags.Remote(map[string]string{
		first: commitA, next: object, next + "^{}": commitB,
	})))
	if err != nil {
		t.Fatal(err)
	}

	if want := map[string]string{first: commitA, next: commitB}; !maps.Equal(got, want) {
		t.Errorf("Tagged = %v; want %v", got, want)
	}
}

func TestTagged_Unreadable(t *testing.T) {
	t.Parallel()

	if got, err := tags.Tagged(t.Context(), serve(t, http.NotFoundHandler())); err == nil {
		t.Errorf("Tagged = %v and no error; want one for a remote that is not there", got)
	}
}

// push pushes an image to host's registry as to, a name with a tag, and returns its digest.
// With beside it is stored as what is beside that image, with annotations.
func push(
	t *testing.T, host, to string, beside *ggcrv1.Descriptor, annotations map[string]string,
) *ggcrv1.Descriptor {
	t.Helper()

	image, err := random.Image(1, 1)
	if err != nil {
		t.Fatal(err)
	}

	if beside != nil {
		var ok bool

		image, ok = mutate.Subject(mutate.Annotations(image, annotations), *beside).(ggcrv1.Image)
		if !ok {
			t.Fatal("an annotated image is no image")
		}
	}

	tag, err := name.NewTag(host + "/" + to)
	if err != nil {
		t.Fatal(err)
	}

	if err = remote.Write(tag, image, remote.WithContext(t.Context())); err != nil {
		t.Fatal(err)
	}

	pushed, err := remote.Head(tag, remote.WithContext(t.Context()))
	if err != nil {
		t.Fatal(err)
	}

	return pushed
}

func TestVersions(t *testing.T) {
	t.Parallel()

	host := strings.TrimPrefix(serve(t, quiet()), "http://")
	for _, tag := range []string{"v0.1.0", "v0.10.0", "v0.2.0", "latest", "v0.3.0-rc.1"} {
		push(t, host, "tool:"+tag, nil, nil)
	}

	got, err := tags.Versions(t.Context(), host+"/tool", "v0.2.0")
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"v0.2.0", "v0.10.0"}; !slices.Equal(got, want) {
		t.Errorf("Versions = %q; want %q", got, want)
	}
}

// An image that is not there, or that only some may read, is told from a registry that
// fails.
func TestVersions_Unreadable(t *testing.T) {
	t.Parallel()

	for status, unpublished := range map[int]bool{
		http.StatusNotFound: true, http.StatusForbidden: true, http.StatusUnauthorized: true,
		http.StatusBadRequest: false,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			host := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v2/" {
					w.WriteHeader(status)
				}
			}))

			_, err := tags.Versions(
				t.Context(), strings.TrimPrefix(host, "http://")+"/tool", "v0.2.0")
			if err == nil || errors.Is(err, tags.ErrUnpublished) != unpublished {
				t.Errorf("Versions = %v; want ErrUnpublished to be %t", err, unpublished)
			}
		})
	}
}

func TestAttested(t *testing.T) {
	t.Parallel()

	const key = "dev.sigstore.bundle.predicateType"

	host := strings.TrimPrefix(serve(t, quiet()), "http://")

	provenance := push(t, host, "tool:"+first, nil, nil)
	push(t, host, "tool:beside", provenance, map[string]string{key: "https://slsa.dev/provenance/v1"})

	other := push(t, host, "tool:"+next, nil, nil)
	push(t, host, "tool:beside-other", other, map[string]string{key: "https://spdx.dev/Document"})

	for version, want := range map[string]struct {
		digest string
		ok     bool
	}{
		first: {provenance.Digest.String(), true},
		next:  {other.Digest.String(), false},
	} {
		ref, ok, err := tags.Attested(t.Context(), host+"/tool", version)
		if err != nil {
			t.Fatal(err)
		}

		if ref != host+"/tool@"+want.digest || ok != want.ok {
			t.Errorf("Attested(%s) = %s, %t; want %s, %t", version, ref, ok, want.digest, want.ok)
		}
	}

	if _, _, err := tags.Attested(t.Context(), host+"/tool", "v9.0.0"); err == nil {
		t.Error("Attested of a version the image has not = no error; want one")
	}
}
