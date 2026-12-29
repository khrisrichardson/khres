// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package bounds_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/bounds"
)

const (
	older = "v1.13.2"
	newer = "v1.14.9"

	first   = "clusters/first.yaml"
	second  = "clusters/second.yaml"
	another = "apps/scheduler.yaml"

	repository = "pkg:github/kubernetes/kubernetes"
	scheduler  = "pkg:oci/kube-scheduler?repository_url=registry.k8s.io/kube-scheduler"
	etcd       = "pkg:oci/etcd?repository_url=registry.k8s.io/etcd"

	// supported is the range of the newer release.
	supported = ">=1.31.0 <1.37.99"

	begin = "# BEGIN " + bounds.Region + "\n"
	end   = "# END " + bounds.Region + "\n"
	empty = "packageRules:\n" + begin + end

	// anywhere lets every pin move to any version, and hold to one range.
	every    = "  matchDepNames:\n  - pkg:github/**\n  - pkg:oci/**\n"
	anywhere = "- description: Anywhere.\n" + every + "  allowedVersions: \"*\"\n"
	hold     = "- description: Hold.\n" + every + "  allowedVersions: \"<1.35.4\"\n"
	untilDay = "  matchJsonata:\n  - \"$now() < '2027-06-01'\"\n"
)

var errNoRelease = errors.New("no such release")

// ask answers as the two releases do.
func ask(_ context.Context, tag string) (bounds.Support, error) {
	images := []string{"registry.k8s.io/kube-scheduler"}

	switch tag {
	case older:
		return bounds.Support{Oldest: "1.30.0", Bound: "1.36.99", Images: images}, nil
	case newer:
		return bounds.Support{Oldest: "1.31.0", Bound: "1.37.99", Images: images}, nil
	case "v1.20.0":
		return bounds.Support{Oldest: "1.40.0", Bound: "1.45.0", Images: images}, nil
	default:
		return bounds.Support{}, errNoRelease
	}
}

// pinned returns a file that pins talos, and Kubernetes at kubernetes by each of purls.
func pinned(talos, kubernetes string, purls ...string) string {
	var b strings.Builder

	b.WriteString("talos: " + talos + " # pin: pkg:github/siderolabs/talos\n")

	for i, purl := range purls {
		b.WriteString(strings.Repeat("k", i+1) + ": " + kubernetes + " # pin: " + purl + "\n")
	}

	return b.String()
}

// apply returns source with the rules of clusters written.
func apply(t *testing.T, source tree.Files, clusters ...string) (tree.Files, error) {
	t.Helper()

	edits, err := bounds.Rules(t.Context(), source, clusters, ask)
	if err != nil {
		return nil, err
	}

	got := maps.Clone(source)
	for i := range edits {
		got[edits[i].Path] = edits[i].Contents
	}

	return got, nil
}

// allowed returns the range the policy of source gives the pin of purl in file.
func allowed(t *testing.T, source tree.Files, file, purl string) string {
	t.Helper()

	rules, err := policy.Stated(t.Context(), source)
	if err != nil {
		t.Fatalf("the policy can't be read: %v\n%s", err, source[policy.File])
	}

	pins, err := khrespins.Markers(t.Context(), source)
	if err != nil {
		t.Fatalf("Markers: %v", err)
	}

	for i := range pins {
		if pins[i].File == file && pins[i].Written == purl {
			return rules.For(&pins[i]).AllowedVersions
		}
	}

	t.Fatalf("%s has no pin of %s", file, purl)

	return ""
}

func TestRules(t *testing.T) {
	for name, tt := range map[string]struct {
		before, want string
	}{
		"patches only stay so":      {"", "~1.35 >=1.31.0 <1.37.99"},
		"anywhere is held to Talos": {anywhere, supported},
		"a hold is only narrowed":   {hold, "<1.35.4 >=1.31.0 <1.37.99"},
		"the last rule counts":      {hold + anywhere, supported},
		"a hold until a day counts": {anywhere + hold + untilDay, "<1.35.4 >=1.31.0 <1.37.99"},
		"a range with a comma": {
			strings.Replace(hold, "<1.35.4", ">1.34, <1.36", 1), ">1.34 <1.36 >=1.31.0 <1.37.99",
		},
		"each side of an or is held": {
			strings.Replace(hold, "<1.35.4", "~1.34||~1.36", 1),
			"~1.34 >=1.31.0 <1.37.99 || ~1.36 >=1.31.0 <1.37.99",
		},
	} {
		source := tree.Files{
			first:       pinned(newer, "v1.35.2", repository, scheduler, etcd),
			another:     pinned(newer, "v1.35.2", scheduler),
			policy.File: "packageRules:\n" + tt.before + begin + end,
		}

		got, err := apply(t, source, "clusters/first.*")
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		for _, purl := range []string{repository, scheduler} {
			if is := allowed(t, got, first, purl); is != tt.want {
				t.Errorf("%s: %s may move to %q, want %q", name, purl, is, tt.want)
			}
		}

		// Neither etcd, which has versions of its own, nor another file's image is held.
		for file, purl := range map[string]string{first: etcd, another: scheduler} {
			if is, was := allowed(t, got, file, purl), allowed(t, source, file, purl); is != was {
				t.Errorf("%s: %s of %s may move to %q, want %q", name, purl, file, is, was)
			}
		}

		again, err := apply(t, got, "clusters/first.*")
		if err != nil || again[policy.File] != got[policy.File] {
			t.Errorf("%s: written again, the rules differ: %v\n%s", name, err, again[policy.File])
		}
	}
}

// Each cluster is held to its own Talos, and no longer once it isn't named.
func TestClusters(t *testing.T) {
	source := tree.Files{
		first: pinned(older, "v1.35.2", repository), second: pinned(newer, "v1.35.2", repository),
		policy.File: "packageRules:\n" + anywhere + begin + end,
	}

	got, err := apply(t, source, first, second)
	if err != nil {
		t.Fatal(err)
	}

	for file, want := range map[string]string{
		first: ">=1.30.0 <1.36.99", second: supported,
	} {
		if is := allowed(t, got, file, repository); is != want {
			t.Errorf("%s may move to %q, want %q", file, is, want)
		}
	}

	both, err := apply(t, source, "clusters/*.yaml")
	if err != nil {
		t.Fatal(err)
	}

	if is := allowed(t, both, second, repository); is != ">=1.31.0 <1.36.99" {
		t.Errorf("one cluster on two releases may move to %q", is)
	}

	if none, err := apply(t, got); err != nil || none[policy.File] != source[policy.File] {
		t.Errorf("without clusters the rules stay: %v\n%s", err, none[policy.File])
	}
}

// A hold that ends leaves the range that Talos supports.
func TestHoldEnds(t *testing.T) {
	got, err := apply(t, tree.Files{
		first:       pinned(newer, "v1.35.2", repository),
		policy.File: "packageRules:\n" + anywhere + hold + untilDay + begin + end,
	}, first)
	if err != nil {
		t.Fatal(err)
	}

	contents := got[policy.File]
	_, rules, _ := strings.Cut(contents, begin)

	always, held, ok := strings.Cut(rules, "matchJsonata")
	if !ok || !strings.Contains(always, `"`+supported+`"`) ||
		!strings.Contains(held, "<1.35.4 >=") {
		t.Errorf("want a rule that always holds, then one until the day:\n%s", rules)
	}
}

func TestRefused(t *testing.T) {
	good := pinned(newer, "v1.35.2", repository)
	ancient := "u: v1.20.0 # pin: pkg:github/siderolabs/talos\n"

	for name, tt := range map[string]struct {
		file, policy, want string
	}{
		"no region":         {good, "packageRules:\n" + anywhere, "has no region"},
		"no policy":         {good, "", "has no region"},
		"a later rule":      {good, empty + anywhere, "a rule after the region"},
		"a later end":       {good, empty + hold + untilDay, "a rule after the region"},
		"no Kubernetes":     {pinned(newer, "v1.35.2", etcd), empty, "is of Kubernetes"},
		"no Talos":          {"k: v1.35.2 # pin: " + repository + "\n", empty, "names the Talos it runs"},
		"nothing in common": {good + ancient, empty, "in common"},
		"no such release":   {pinned("v1.1.1", "v1.35.2", repository), empty, errNoRelease.Error()},
		"no version":        {pinned(newer, "main", repository), empty, "names no release"},
	} {
		source := tree.Files{first: tt.file, policy.File: tt.policy}

		if _, err := apply(t, source, first); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: got %v, want an error with %q", name, err, tt.want)
		}
	}

	edits, err := bounds.Rules(t.Context(), tree.Files{first: good}, nil, ask)
	if err != nil || len(edits) > 0 {
		t.Errorf("without clusters: %v, %v, want nothing", edits, err)
	}
}
