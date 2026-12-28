// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package registry_test

import (
	"net/http"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"go.uber.org/goleak"

	"dagger/validate/registry"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

// An image pushed can be read back, and each push of its manifest is counted, but no
// read is.
func TestRegistry(t *testing.T) {
	r, err := registry.Serve(t.Context(), "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if closeErr := r.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()

	tag, err := name.NewTag(r.Address + "/image:v1")
	if err != nil {
		t.Fatal(err)
	}

	image, err := random.Image(1, 1)
	if err != nil {
		t.Fatal(err)
	}

	// A connection kept open would outlive the test.
	client := remote.WithTransport(&http.Transport{DisableKeepAlives: true})

	for want := range 2 {
		if got := r.Pushed(); len(got) != want {
			t.Fatalf("Pushed = %q; want %d", got, want)
		}

		if err := remote.Write(tag, image, client); err != nil {
			t.Fatal(err)
		}

		if _, err := remote.Get(tag, client); err != nil {
			t.Fatal(err)
		}
	}
}
