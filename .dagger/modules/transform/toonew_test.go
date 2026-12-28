// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io"
	"log"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"

	"dagger/transform/updates"
)

// An image waits until it was built by the cutoff of each pin that moves to it, the
// update policy's for a pin it states one for. One with no date, or with one that a
// reproducible build writes for none, waits, and one that can't be read is an error.
func TestTooNew(t *testing.T) {
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	server := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(server.Close)

	repository := strings.TrimPrefix(server.URL, "http://") + "/o/x"
	push := func(tag string, at time.Time) string {
		img, err := random.Image(1, 1)
		if err != nil {
			t.Fatal(err)
		}

		if img, err = mutate.CreatedAt(img, ggcrv1.Time{Time: at}); err != nil {
			t.Fatal(err)
		}

		ref, err := name.NewTag(repository + ":" + tag)
		if err != nil {
			t.Fatal(err)
		}

		if err := remote.Write(ref, img); err != nil {
			t.Fatal(err)
		}

		return ref.String()
	}

	fresh := push("fresh", now.Add(-2*time.Hour))
	days4 := push("days4", now.AddDate(0, 0, -4))
	atCutoff := push("at-cutoff", time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC))
	epoch := push("epoch", time.Unix(0, 0))
	zipEpoch := push("zip-epoch", time.Date(1980, 1, 1, 0, 0, 1, 0, time.UTC))
	unset := push("unset", time.Time{})

	const (
		purl   = "pkg:oci/x?repository_url=ghcr.io/o/x"
		noDate = "no known build date"
	)

	line := "X: v1.0.0 # pin: " + purl + " # kpt-set: ${ghcr.io/o/x:tag}\n"
	source := tree.Files{
		"a.yaml": line, "b.yaml": line,
		updates.File: "packageRules:\n- description: why\n  matchFileNames: [b.yaml]\n" +
			"  minimumReleaseAge: 7 days\n",
	}

	pins, err := khrespins.Marked(t.Context(), source)
	if err != nil || len(pins) != 2 {
		t.Fatalf("Marked = %+v, %v; want two pins", pins, err)
	}

	tooNew, err := (&Transform{ReleaseAgeDays: 3}).tooNew(t.Context(), source, now)
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name, image, says string
		of                []marker.Pin
	}{
		{"two hours old", fresh, "built 2026-12-28T07:00:00Z", pins[:1]},
		{"four days old", days4, "", pins[:1]},
		{"built at the cutoff", atCutoff, "", pins[:1]},
		{"four days old, by the policy", days4, "wants 2026-12-21", pins[1:]},
		{"four days old, for both", days4, "wants 2026-12-21", pins},
		{"dated 1970", epoch, noDate, pins[:1]},
		{"dated 1980", zipEpoch, noDate, pins[:1]},
		{"with no date", unset, noDate, pins[:1]},
	} {
		why, err := tooNew(t.Context(), c.of, c.image)
		if err != nil || (why == "") != (c.says == "") || !strings.Contains(why, c.says) {
			t.Errorf("%s: tooNew = %q, %v; want it to say %q", c.name, why, err, c.says)
		}
	}

	if why, err := tooNew(t.Context(), pins, repository+":none"); err == nil {
		t.Errorf("tooNew of no image = %q; want an error", why)
	}

	if _, err := (&Transform{ReleaseAgeDays: -1}).tooNew(t.Context(), source, now); err == nil {
		t.Error("tooNew with a negative age: want an error")
	}
}
