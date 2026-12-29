// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
)

// How a run ended is told beside its changes: a refused pin is a finding, and
// one that could not be judged is could not run, whose reason names the
// refused ones too. A pin that waits is named, and is no fault.
func TestAppliedOf(t *testing.T) {
	const (
		down    = "pkg:github/o/down at v1: connection refused"
		message = "no tag v9"
	)

	refused := []pinsapply.Refusal{
		{File: projectPath, Rule: pinsapply.RuleMissing, Message: message},
	}
	written := map[string]string{"other": "moved"}
	held := []pinsapply.Refusal{{File: "x.yaml", Rule: pinsapply.RuleTooNew, Message: "waits"}}

	for _, c := range []struct {
		name   string
		result pinsapply.Result
		want   outcome.Outcome
		says   []string
	}{
		{"every pin moved", pinsapply.Result{Written: written}, outcome.Clean, nil},
		{
			"one refused",
			pinsapply.Result{Written: written, Refused: refused},
			outcome.Findings,
			[]string{projectPath, pinsapply.RuleMissing, message},
		},
		{
			"one not judged",
			pinsapply.Result{Written: written, Unjudged: []string{down}},
			outcome.CouldNotRun,
			[]string{down},
		},
		{
			"both",
			pinsapply.Result{Written: written, Refused: refused, Unjudged: []string{down}},
			outcome.CouldNotRun,
			[]string{down, projectPath, pinsapply.RuleMissing, message},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.result.Examined, c.result.Held = []string{projectPath}, held
			run := outcome.NewRun("pins apply", "v0.0.0")
			receive(run, &c.result)

			got, err := appliedOf(run, &c.result, nil)
			if err != nil {
				t.Fatal(err)
			}

			if got.Outcome != c.want.String() || (got.Reason == "") != (c.want == outcome.Clean) ||
				got.Held != "x.yaml: waits" {
				t.Errorf("appliedOf = %+v; want %s", got, c.want)
			}

			for _, want := range c.says {
				if !strings.Contains(got.Reason, want) || !strings.Contains(got.Receipt, "invocations") {
					t.Errorf("appliedOf = %+v; want its reason to say %q", got, want)
				}
			}
		})
	}
}

// The digest of an image of several platforms is its index's, not a platform's;
// a tag the registry does not have is none, and one it refuses to look up is an
// error.
func TestImageDigest(t *testing.T) {
	refuse := false
	served := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refuse {
			w.WriteHeader(http.StatusForbidden)

			return
		}

		served.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	repository := strings.TrimPrefix(server.URL, "http://") + "/o/x"

	tag, err := name.NewTag(repository + ":v1")
	if err != nil {
		t.Fatal(err)
	}

	index, err := random.Index(1, 1, 2)
	if err != nil {
		t.Fatal(err)
	}

	want, err := index.Digest()
	if err != nil {
		t.Fatal(err)
	}

	if err := remote.WriteIndex(tag, index); err != nil {
		t.Fatal(err)
	}

	if got, ok, err := imageDigest(t.Context(), repository, "v1"); got != want.String() || !ok ||
		err != nil {
		t.Errorf("imageDigest(v1) = %q, %v, %v; want the index's, %s", got, ok, err, want)
	}

	if got, ok, err := imageDigest(t.Context(), repository, "v2"); got != "" || ok || err != nil {
		t.Errorf("imageDigest(v2) = %q, %v, %v; want no such tag", got, ok, err)
	}

	refuse = true

	if got, ok, err := imageDigest(t.Context(), repository, "v1"); err == nil {
		t.Errorf("imageDigest = %q, %v; want the registry's refusal", got, ok)
	}
}

// The registrations this module imports name what reads a release's files: a
// lookup that is stopped before it asks says so, not that nothing reads them.
func TestReleaseFilesRegistered(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	stop()

	_, _, err := pinsapply.ReleaseFiles("")(ctx, pinsapply.ReleaseFile{
		Repository: "acme/tool", Tag: "v1", Name: "tool",
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("ReleaseFiles = %v, want the reader's own answer", err)
	}
}

// The registrations this module imports name what reads CodeRabbit's archives, as
// TestReleaseFilesRegistered says of a release's files.
func TestArchivesRegistered(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	stop()

	read := pinsapply.RegisteredArchives()["cli.coderabbit.ai"]
	if read == nil {
		t.Fatal("nothing reads the archives of cli.coderabbit.ai")
	}

	_, _, err := read(ctx, "https://cli.coderabbit.ai/releases/latest/x.zip", "1.0.0")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("the reader = %v, want its own answer", err)
	}
}
