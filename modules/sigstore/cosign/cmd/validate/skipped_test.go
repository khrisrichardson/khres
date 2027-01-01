// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

// A pin that a rule skips is noted with the policy file, of whatever kind it is, so a clean receipt
// does not read as one whose every signature was verified.
func TestNoteSkipped(t *testing.T) {
	const (
		digest = "@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		file   = "policy.yaml"
	)

	source := tree.Files{"env.yaml": "A: v1" + digest + marks +
		"pkg:oci/a?repository_url=ghcr.io/example/a\n" +
		"B: v1" + digest + marks + "pkg:generic/tool.zip?download_url=" + plantedFile + "\n"}

	pins, err := khrespins.Marked(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	rules, err := policy.Parse("apiVersion: " + policy.APIVersion + "\nkind: " + policy.Kind +
		"\nrules:\n- image: \"*\"\n  skip: true\n- image: \"**\"\n  skip: true\n")
	if err != nil {
		t.Fatal(err)
	}

	for i := range rules {
		rules[i].File = file
	}

	examined, found, err := newVerifier().pins(t.Context(), rules, pins)
	if err != nil || len(found) != 0 || len(examined) != 2 {
		t.Fatalf("pins = %v, %v, %v, want both examined and none found", examined, found, err)
	}

	signed := input{outcome.KindContainerImage, "pkg:oci/signed", nil}

	for name, tc := range map[string]struct {
		pinned []input
		want   []string
	}{
		"some": {append(slices.Clone(examined), signed), []string{
			"1 of 3 pins are held to a signature",
			examined[0].uri + ": no signature is asked for, by a rule of " + file,
			examined[1].uri + ": no signature is asked for, by a rule of " + file,
		}},
		"none": {[]input{signed}, nil},
	} {
		run := outcome.NewRun("cosign-validate signatures", "v0.0.0")
		outcome.Reported(run, outcome.KindContainerImage, signed.uri)
		judge(run, nil)
		note(run, tc.pinned, nil, nil)

		notes := run.Invocations[0].ToolExecutionNotifications

		got := make([]string, 0, len(notes))
		for _, n := range notes {
			got = append(got, *n.Message.Text)
		}

		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: notes =\n%s\nwant\n%s", name, strings.Join(got, "\n"),
				strings.Join(tc.want, "\n"))
		}

		if of := outcome.Of(run); of != outcome.Clean {
			t.Errorf("%s: outcome = %v, want %v", name, of, outcome.Clean)
		}
	}
}

// A rule that skips a pin holds only where no other file asks for its signature.
func TestSkippedBy(t *testing.T) {
	const of = "ghcr.io/example/a"

	skip := policy.Rule{Image: of, Skip: true, File: "one.yaml"}
	also := policy.Rule{Image: of, Skip: true, File: "two.yaml"}
	signer := policy.Rule{Image: of, File: "signer.yaml"}

	for name, tc := range map[string]struct {
		rules []policy.Rule
		want  []string
	}{
		"two files":   {[]policy.Rule{skip, also}, []string{"one.yaml", "two.yaml"}},
		"with signer": {[]policy.Rule{skip, signer}, nil},
		"ungoverned":  {nil, nil},
	} {
		if got := skippedBy(tc.rules, of); !slices.Equal(got, tc.want) {
			t.Errorf("%s: skippedBy = %q, want %q", name, got, tc.want)
		}
	}
}
