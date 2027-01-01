// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

// Parts of a node's configuration: one that names two images, and the head of
// its policy.
const (
	images = "apiVersion: v1alpha1\nkind: KubeletConfig\nimage: ghcr.io/siderolabs/kubelet:v1\n---\n" +
		"version: v1alpha1\nmachine:\n  type: worker\n  install:\n    image: example.com/installer:v1\n"
	noImages   = "version: v1alpha1\nmachine:\n  type: worker\n"
	policyHead = "---\napiVersion: v1alpha1\nkind: ImageVerificationConfig\n"
)

// A node that names images and has no rule for any is a finding, in one form
// of configuration or the other. A rule that skips every image leaves the node
// unverified on purpose, and one that denies them rejects each. An image no
// rule matches is allowed.
func TestNode(t *testing.T) {
	for name, tc := range map[string]struct {
		contents string
		images   int
		rules    []string
	}{
		"no policy":         {images, 2, []string{ruleNoPolicy}},
		"a policy, no rule": {images + policyHead, 2, []string{ruleNoPolicy}},
		"no image":          {noImages, 0, nil},
		"every image skipped": {
			images + policyHead + "rules:\n# An unsigned registry.\n- image: \"*\"\n  skip: true\n", 2, nil,
		},
		"every image denied": {
			images + policyHead + "rules:\n- image: \"*\"\n  deny: true\n", 2,
			[]string{ruleRejects, ruleRejects},
		},
		"one image denied": {
			images + policyHead + "rules:\n- image: example.com/*\n  deny: true\n", 2,
			[]string{ruleRejects},
		},
	} {
		n, found, err := newVerifier().node(t.Context(), nodeFile, tc.contents)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		var rules []string

		for _, f := range found {
			rules = append(rules, f.rule)

			if f.uri != nodeFile {
				t.Errorf("%s: found at %s, want %s", name, f.uri, nodeFile)
			}
		}

		if !slices.Equal(rules, tc.rules) {
			t.Errorf("%s: found %q, want %q", name, rules, tc.rules)
		}

		if want := (node{file: nodeFile, images: tc.images}); n != want {
			t.Errorf("%s: node = %+v, want %+v", name, n, want)
		}
	}
}

// A node that Talos's types can't read, as when a later Talos rendered it, is an
// error, whatever its policy says of the rest.
func TestNodeUnread(t *testing.T) {
	contents := images + "---\napiVersion: v1alpha1\nkind: NoSuchConfig\n" + policyHead +
		"rules:\n- image: \"*\"\n  skip: true\n"

	_, _, err := newVerifier().node(t.Context(), nodeFile, contents)
	if err == nil || !strings.Contains(err.Error(), "NoSuchConfig") {
		t.Errorf("node = %v, want an error naming the document's kind", err)
	}
}

// An image that is no image reference is an error, rather than one no rule
// governs, which a node allows.
func TestNodeMalformedImage(t *testing.T) {
	const malformed = "example.com//installer:v1"

	contents := strings.Replace(images, "example.com/installer:v1", malformed, 1) +
		policyHead + "rules:\n- image: ghcr.io/*\n  skip: true\n"

	_, _, err := newVerifier().node(t.Context(), nodeFile, contents)
	if err == nil || !strings.Contains(err.Error(), malformed) {
		t.Errorf("node = %v, want an error naming the image", err)
	}
}

// Only an image whose rule names a signer is held to a signature, whether it
// verifies or not.
func TestNodeHeld(t *testing.T) {
	const signer = "rules:\n- image: example.com/*\n  skip: true\n" +
		"- image: ghcr.io/siderolabs/*\n  publicKey:\n    certificate: none\n"

	n, found, err := newVerifier().node(t.Context(), nodeFile, images+policyHead+signer)
	if want := (node{nodeFile, 2, 1}); err != nil || n != want || len(found) != 1 {
		t.Errorf("node = %+v, %v, %v, want %+v and its key rejected", n, found, err, want)
	}
}

// A note says how many of a node's images are held to a signature, and leaves
// the outcome as it is.
func TestNote(t *testing.T) {
	run := outcome.NewRun("cosign-validate signatures", "v0.0.0")
	outcome.Reported(run, outcome.KindFile, nodeFile)
	judge(run, nil)
	note(run, nil, []node{{nodeFile, 3, 2}, {"none.yaml", 0, 0}}, nil)

	const want = nodeFile + ": 2 of 3 images are held to a signature"

	notes := run.Invocations[0].ToolExecutionNotifications
	if len(notes) != 1 || *notes[0].Message.Text != want {
		t.Errorf("notes = %v, want one, for the node that names images", notes)
	}

	if got := outcome.Of(run); got != outcome.Clean {
		t.Errorf("outcome = %v, want %v", got, outcome.Clean)
	}
}

// A policy file with a rule that no pin matches is named with the comment that has it dropped,
// unless it has that line, and one whose every rule governs a pin isn't.
func TestIdles(t *testing.T) {
	const (
		used   = "ghcr.io/o/used"
		config = "apiVersion: v1alpha1\nkind: ImageVerificationConfig\nrules:\n"
		rule   = "- image: ghcr.io/o/"
		both   = config + rule + "used\n  skip: true\n" + rule + "unused\n  skip: true\n"
	)

	read := func(contents string) func(string) (string, error) {
		return func(string) (string, error) { return contents, nil }
	}
	pins := []marker.Pin{{
		Purl: "pkg:oci/used?repository_url=" + used, Version: "v1",
		Algorithm: "sha256", Digest: strings.Repeat("0", 64),
	}}

	for name, tt := range map[string]struct {
		contents string
		want     []idle
	}{
		"unnamed": {both, []idle{{nodeFile, 1}}},
		"named":   {policy.KeptLine + "\n" + both, nil},
		"used":    {config + rule + "used\n  skip: true\n", nil},
	} {
		rules, err := policy.Read([]string{nodeFile}, read(tt.contents))
		if err != nil {
			t.Fatal(err)
		}

		got, err := idles(rules, pins, read(tt.contents))
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("%s: idles = %v, %v; want %v", name, got, err, tt.want)
		}
	}

	run := outcome.NewRun("cosign-validate signatures", "v0.0.0")
	outcome.Reported(run, outcome.KindFile, nodeFile)
	judge(run, nil)
	note(run, nil, nil, []idle{{nodeFile, 1}})

	notes := run.Invocations[0].ToolExecutionNotifications
	if len(notes) != 1 || !strings.HasPrefix(*notes[0].Message.Text, nodeFile+": 1 of") ||
		!strings.Contains(*notes[0].Message.Text, policy.KeptLine) ||
		outcome.Of(run) != outcome.Clean {
		t.Errorf("notes = %v, %v; want one naming the file and the comment", notes, outcome.Of(run))
	}
}
