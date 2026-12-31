// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/v1/remote/transport"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

// The image, reference, archive, node and denial of the tests.
const (
	talosImage    = "ghcr.io/siderolabs/talos"
	talosDigest   = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	talosRef      = talosImage + ":v1.12.0@" + talosDigest
	archiveSource = "cli.coderabbit.ai/releases"
	nodeFile      = "examples/node.yaml"
	denial        = "denied"
)

// judge records what was examined as artifacts and each finding as a result
// at its uri, by its rule; with nothing found, the run is clean.
func TestJudge(t *testing.T) {
	examined := []string{imagePURL(talosImage, talosRef), nodeFile}

	clean := outcome.NewRun("cosign-validate signatures", "v0.0.0")
	outcome.Reported(clean, outcome.KindFile, examined...)
	judge(clean, nil)

	if got := outcome.Of(clean); got != outcome.Clean {
		t.Errorf("clean outcome = %v, want %v", got, outcome.Clean)
	}

	if len(clean.Artifacts) != len(examined) {
		t.Errorf("artifacts = %d, want %d", len(clean.Artifacts), len(examined))
	}

	found := outcome.NewRun("cosign-validate signatures", "v0.0.0")
	outcome.Reported(found, outcome.KindFile, examined...)
	judge(found, []finding{{nodeFile, ruleRejects, denial}})

	if got := outcome.Of(found); got != outcome.Findings {
		t.Fatalf("found outcome = %v, want %v", got, outcome.Findings)
	}

	r := found.Results[0]
	if *r.RuleID != ruleRejects || *r.Message.Text != denial ||
		*r.Locations[0].PhysicalLocation.ArtifactLocation.URI != nodeFile {
		t.Errorf("result = %s %s at %s", *r.RuleID, *r.Message.Text,
			*r.Locations[0].PhysicalLocation.ArtifactLocation.URI)
	}
}

// A host that cannot be reached, or that answers with an error or in part, or
// Sigstore's trusted root that cannot be fetched, is unreachable, whatever else
// went wrong beside it; one that answers that it has no such thing is not.
func TestUnreachable(t *testing.T) {
	refused := &url.Error{Op: "Get", URL: "https://ghcr.io/v2/", Err: errors.New("refused")}

	for name, tc := range map[string]struct {
		err  error
		want bool
	}{
		"refused":      {fmt.Errorf("failed to resolve %s: %w", talosRef, refused), true},
		"trusted root": {fmt.Errorf("the rule: %w", fmt.Errorf("%w: offline", errTrustedRoot)), true},
		"answered":     {errors.New("no valid signature found"), false},
		"server error": {fmt.Errorf("the bundle: %w", &fetch.StatusError{Code: 503}), true},
		"refusing":     {fmt.Errorf("the bundle: %w", &fetch.StatusError{Code: 403}), true},
		"none there":   {fmt.Errorf("the bundle: %w", fetch.ErrNotFound), false},
		"cut short":    {fmt.Errorf("the bundle: %w", io.ErrUnexpectedEOF), true},
		"registry refusing": {
			fmt.Errorf("the tag: %w", &transport.Error{StatusCode: http.StatusForbidden}), true,
		},
		"registry has none": {
			fmt.Errorf("the tag: %w", &transport.Error{StatusCode: http.StatusNotFound}), false,
		},
		"one of several": {
			fmt.Errorf("no signature: %w", errors.Join(errors.New("no bundle"),
				&transport.Error{StatusCode: http.StatusNotFound},
				&transport.Error{StatusCode: http.StatusTooManyRequests})),
			true,
		},
	} {
		if got := unreachable(tc.err); got != tc.want {
			t.Errorf("%s: unreachable() = %v, want %v", name, got, tc.want)
		}
	}
}

// sorted makes nothing of nil, a finding by ruleNoRule of a noRuleError,
// wrapped or not, one by the rule it is given of any other error, and the
// check's error of an unreachable host.
func TestSorted(t *testing.T) {
	uri := imagePURL(talosImage, talosRef)

	if got, err := sorted(uri, ruleRejects, nil); got != nil || err != nil {
		t.Errorf("sorted(nil) = %v, %v; want nothing", got, err)
	}

	none := fmt.Errorf("%s: %w", uri, noRuleError{"no rule governs it"})
	if got, err := sorted(uri, ruleRejects, none); err != nil ||
		!slices.Equal(got, []finding{{uri, ruleNoRule, none.Error()}}) {
		t.Errorf("sorted(no rule) = %v, %v", got, err)
	}

	denied := errors.New(denial)
	if got, err := sorted(uri, ruleRejects, denied); err != nil ||
		!slices.Equal(got, []finding{{uri, ruleRejects, denial}}) {
		t.Errorf("sorted(denied) = %v, %v", got, err)
	}

	refused := &url.Error{Op: "Get", URL: "https://ghcr.io/v2/", Err: errors.New("refused")}
	if got, err := sorted(uri, ruleRejects, refused); got != nil || !errors.Is(err, refused) {
		t.Errorf("sorted(refused) = %v, %v; want the error", got, err)
	}
}

// An archive no rule governs is by ruleNoRule, and one whose rule does not
// skip it by ruleArchiveSkip.
func TestArchiveRules(t *testing.T) {
	uri := "https://" + archiveSource

	for name, tc := range map[string]struct {
		rules, want string
	}{
		"no rule": {"- image: github.com/koalaman/shellcheck\n  skip: true\n", ruleNoRule},
		"signer": {
			"- image: " + archiveSource + "\n  keyless:\n    issuer: https://example.com\n" +
				"    subject: someone\n",
			ruleArchiveSkip,
		},
	} {
		rules, err := policy.Parse("apiVersion: v1alpha1\nkind: ImageVerificationConfig\n" +
			"rules:\n" + tc.rules)
		if err != nil {
			t.Fatal(err)
		}

		got, err := sorted(uri, ruleArchiveSkip, archive(rules, archiveSource))
		if err != nil || len(got) != 1 || got[0].rule != tc.want || got[0].uri != uri {
			t.Errorf("%s: sorted(archive()) = %v, %v; want one by %s", name, got, err, tc.want)
		}
	}
}

// An image reference no rule governs is a noRuleError naming the image.
func TestPinnedRefNoRule(t *testing.T) {
	err := newVerifier().pinnedRef(t.Context(), nil, talosImage, talosRef)

	if _, ok := errors.AsType[noRuleError](err); !ok {
		t.Fatalf("pinnedRef() = %v, want a noRuleError", err)
	}

	want := "no " + policy.Kind + " rule governs " + talosImage
	if !strings.HasPrefix(err.Error(), want) {
		t.Errorf("pinnedRef() = %q, want it to begin %q", err, want)
	}
}

// The package URL of an image names its repository, readable, and its digest
// when it has one.
func TestImagePURL(t *testing.T) {
	for ref, want := range map[string]string{
		talosRef: "pkg:oci/talos@" + talosDigest + "?repository_url=" + talosImage,
		"":       "pkg:oci/talos?repository_url=" + talosImage,
	} {
		if got := imagePURL(talosImage, ref); got != want {
			t.Errorf("imagePURL(%q) = %q, want %q", ref, got, want)
		}
	}
}

// Each file's rule for an image must hold, whichever file is read first.
func TestPinnedRefFiles(t *testing.T) {
	denies := policy.Rule{Image: talosImage, Deny: true, File: "own.yaml"}
	skips := policy.Rule{Image: talosImage, Skip: true, File: "nodes.yaml"}
	other := policy.Rule{Image: "ghcr.io/*", Deny: true, File: "other.yaml"}

	for _, rules := range [][]policy.Rule{{skips, denies, other}, {other, denies, skips}} {
		err := newVerifier().pinnedRef(t.Context(), rules, talosImage, talosRef)
		if err == nil || strings.Count(err.Error(), "\n") != 1 {
			t.Errorf("pinnedRef() by %+v = %v; want both that deny it", rules, err)
		}
	}
}
