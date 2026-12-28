// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins_test

import (
	"io"
	"log"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/crane"
	"github.com/google/go-containerregistry/pkg/registry"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"

	_ "github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
)

// What this package registers reads an image's build date from its registry.
func TestRegistered(t *testing.T) {
	server := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(server.Close)

	want := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

	img, err := mutate.CreatedAt(empty.Image, ggcrv1.Time{Time: want})
	if err != nil {
		t.Fatal(err)
	}

	image := strings.TrimPrefix(server.URL, "http://") + "/o/x:v1"
	if err := crane.Push(img, image); err != nil {
		t.Fatal(err)
	}

	if got, err := apply.BuildDates()(t.Context(), image); err != nil || !got.Equal(want) {
		t.Errorf("the build date of an image = %v, %v; want %v", got, err, want)
	}
}
