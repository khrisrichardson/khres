// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

// A setter is held when a rule rejects any of what it writes, by the first that one does, and
// each setter of a value is. One whose values are all accepted is not.
func TestUnverified(t *testing.T) {
	ts := newTestSigstore(t)
	s := ts.sign(t, []byte(released), testSubject, testIssuer)
	(&releaseHost{served: map[string]string{tool().URL() + ".bundle": s.bundle(t, ts)}}).hosts(t)

	image := func(name string) string { return "registry.example/" + name }
	pinned := func(name string, setters ...string) candidate {
		return candidate{image: image(name), ref: image(name) + "@" + talosDigest, setters: setters}
	}
	unsigned := tool()
	unsigned.Name = "unsigned.tar.gz"

	got := trusting(ts).unverified(t.Context(), ruled(t, "policy.yaml",
		signedBy(tool().Repository(), testSubject)+
			"- image: "+image("passed")+"\n  skip: true\n- image: "+image("*")+"\n  deny: true\n"),
		[]candidate{
			{asset: tool(), setters: []string{"accepted"}},
			pinned("passed", "passed", "both"),
			pinned("denied", "the-tag", "the-digest"),
			pinned("first", "both"),
			pinned("second", "both"),
			{asset: unsigned, setters: []string{"asset"}},
		})

	want := []struct{ setter, reason string }{
		{"asset", unsigned.URL() + ": the release publishes no Sigstore bundle"},
		{"both", image("first") + "@" + talosDigest + ": denied"},
		{"the-digest", image("denied") + "@" + talosDigest + ": denied"},
		{"the-tag", image("denied") + "@" + talosDigest + ": denied"},
	}

	if len(got) != len(want) {
		t.Fatalf("unverified() = %+v, want %d", got, len(want))
	}

	for i, w := range want {
		if got[i].Setter != w.setter || !strings.HasPrefix(got[i].Reason, w.reason) {
			t.Errorf("unverified()[%d] = %+v, want %+v", i, got[i], w)
		}
	}
}

// A value that pins no image by digest is no candidate, and an asset that is not pinned by one is
// an error, rather than one left out.
func TestCandidatesUnpinned(t *testing.T) {
	parse := func(lines ...string) []khrespins.Pin {
		var pins []khrespins.Pin

		for _, line := range lines {
			ps, ok := khrespins.Parse(line)
			if !ok {
				t.Fatalf("Parse(%q) failed", line)
			}

			pins = append(pins, ps...)
		}

		return pins
	}

	const other = "ghcr.io/siderolabs/talos"

	got, err := candidates(parse(
		"A: v1.9.0 # kpt-set: ${"+factory+"}",
		"B: v2@sha256:"+digestHex+" # kpt-set: ${"+other+"}",
	), []string{factory, other, "not pinned"})
	noError(t, err)

	if len(got) != 1 || got[0].image != other || !slices.Equal(got[0].setters, []string{other}) {
		t.Errorf("candidates() = %+v, want %s alone", got, other)
	}

	got, err = candidates(parse("C: v0.12.0 # kpt-set: ${"+shellchk+"}"), []string{shellchk})
	if err == nil || !strings.Contains(err.Error(), "not immutable") {
		t.Errorf("candidates() of an asset with no digest = %+v, %v; want an error", got, err)
	}
}

// What names no image by digest, no release file and no archive is an error before anything is
// read, so it is never taken for one a rule accepts.
func TestRejectionOfNothing(t *testing.T) {
	v := &CosignValidate{}

	for _, image := range []string{talosImage + ":v1.9.0", ""} {
		if reason, err := v.ImageRejection(t.Context(), nil, image); reason != "" || err == nil {
			t.Errorf("ImageRejection(%q) = %q, %v; want an error", image, reason, err)
		}
	}

	file := tool().Name

	for _, f := range []struct{ repository, file string }{
		{"o", file}, {"/x", file}, {"o/", file}, {"o/x", ""}, {"o/x/y", file}, {"o/x", "a/" + file},
	} {
		reason, err := v.ReleaseFileRejection(
			t.Context(), nil, f.repository, "v1.0.0", f.file, talosDigest)
		if reason != "" || err == nil || !strings.Contains(err.Error(), "names no file") {
			t.Errorf("ReleaseFileRejection(%+v) = %q, %v; want an error", f, reason, err)
		}
	}

	if reason, err := v.ArchiveRejection(t.Context(), nil, "tool.zip"); reason != "" || err == nil {
		t.Errorf("ArchiveRejection() = %q, %v; want an error", reason, err)
	}
}
