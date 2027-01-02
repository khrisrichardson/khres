// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"

	"dagger/pins/floors"
	"dagger/pins/updates"
)

// rubyGems is osv.dev's name for the packages of RubyGems.
const rubyGems = "RubyGems"

// numbered is an ecosystem with an order of its own: its versions are an r and a number.
var numbered = marked.OSV{
	Ecosystem: rubyGems,
	Packages: func(pin *marker.Pin) (string, bool) {
		if _, elsewhere := marker.OtherRegistry(pin.Purl); elsewhere {
			return "", false
		}

		return strings.CutPrefix(pin.Purl, "pkg:gem/")
	},
	Order: func(a, b string) (int, error) {
		first, err := strconv.Atoi(strings.TrimPrefix(a, "r"))
		if err != nil {
			return 0, fmt.Errorf("read %s: %w", a, err)
		}

		second, err := strconv.Atoi(strings.TrimPrefix(b, "r"))
		if err != nil {
			return 0, fmt.Errorf("read %s: %w", b, err)
		}

		return cmp.Compare(first, second), nil
	},
	Releases: func(context.Context, string) ([]marked.Release, error) { return nil, nil },
}

// init registers the source of its advisories, as the package that knows an ecosystem does.
//
//nolint:gochecknoinits // a registration is for the whole program, whatever test is run
func init() {
	numbered.RegisterOrder()
	advisories.Register(&advisories.Source{
		Name: "ruby", Files: marked.Files, Find: numbered.Packages.Find, Outputs: marked.Floors,
		Marks: numbered.Packages.Marks, Pinned: numbered.Packages.Pinned, Fetch: numbered.Fetch,
		RaiseWithin: numbered.RaiseWithin, Unread: numbered.Unread,
	})
}

// numberedRecord is an advisories file with one vulnerability of my-tool, which names a version
// that numbered can't read too.
const numberedRecord = `{"asked": {"ruby": ["my-tool"]}, "ruby": {"vulnerabilities": [{
  "id": "GHSA-1", "affected": [{
    "package": {"ecosystem": "RubyGems", "name": "my-tool"},
    "ranges": [{"type": "ECOSYSTEM", "events": [{"introduced": "0"}, {"fixed": "r10"}]}],
    "versions": ["2004d"]
  }]}]}}`

// A pin of a package registered with an order of its own is raised to its fix by that order, or
// named with the fix when a rule keeps it, and one of another registry is judged by nothing.
func TestHeldFixes_Ordered(t *testing.T) {
	const (
		file     = "a/tools.yaml"
		pin      = "a: r9 # pin: pkg:gem/my-tool\n"
		approval = "packageRules:\n- description: planted\n  matchDepNames: ['pkg:gem/*']\n" +
			"  dependencyDashboardApproval: true\n"
	)

	of := func(contents, policy string) (*floors.Floored, error) {
		return floors.Of(t.Context(), tree.Files{
			file: contents, updates.File: policy, floors.File: numberedRecord,
		})
	}

	got, err := of(pin, "")
	if err != nil || len(got.Held) != 0 || len(got.Edits) != 1 || !got.Judged {
		t.Errorf("Of = %+v, %v; want one edit", got, err)
	} else if raised := got.Edits[0].Contents; !strings.HasPrefix(raised, "a: r10 ") {
		t.Errorf("raised to %q; want r10", raised)
	}

	got, err = of(pin, approval)
	if err != nil || len(got.Held) != 1 || len(got.Edits) != 0 ||
		!strings.Contains(got.Held[0].Message, "my-tool r9 has GHSA-1, which r10 fixes") {
		t.Errorf("Of, waiting for approval = %+v, %v; want the fix held", got, err)
	}

	if got, err = of(strings.Replace(pin, "r9", "latest", 1), ""); err == nil {
		t.Errorf("Of a pin of latest = %+v; want an error", got)
	}

	elsewhere := strings.Replace(pin, "my-tool", "my-tool?repository_url="+gemMirror, 1)
	if got, err = of(elsewhere, ""); err != nil || got.Judged || len(got.Edits) != 0 {
		t.Errorf("Of a pin of another registry = %+v, %v; want nothing judged", got, err)
	}
}

// A version that a vulnerability names and the order can't read is named, whatever is pinned.
func TestHeldFixes_Unordered(t *testing.T) {
	got, err := floors.Of(t.Context(), tree.Files{floors.File: numberedRecord})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"ruby my-tool 2004d of GHSA-1"}; !slices.Equal(got.Unread, want) {
		t.Errorf("Unread = %q; want %q", got.Unread, want)
	}
}
