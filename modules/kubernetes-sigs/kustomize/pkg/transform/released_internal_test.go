// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

const (
	floorSource = "https://example.invalid/a"
	// youngest is the detail of a result when the floor passed over ver120.
	youngest = ver120 + ", the newest, was published 2026-12-10"
	// youngestAt is when it was published, as such a result's tag holds it.
	youngestAt = "2026-12-10T00:00:00Z"
)

// cutoff is the release-age floor's cutoff in these tests.
var cutoff = time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)

// withCutoff sets the release-age floor's cutoff to at for the test.
func withCutoff(t *testing.T, at time.Time) {
	t.Helper()

	was := releasedBefore
	releasedBefore = func() (time.Time, error) { return at, nil }

	t.Cleanup(func() { releasedBefore = was })
}

// floorEngine returns an engine over versions, each published at the time
// released gives it, targeting a.yaml.
func floorEngine(versions []string, released map[string]time.Time) *ListEngine[string] {
	e := NewListEngine(floorSource, &BaseEngine[string]{
		Name: floorSource, Index: krm.NewIndex(nil), NameFn: func(s string) string { return s },
		Selectors: []krm.TargetSelector{{Path: "a.yaml"}},
	}, nil, nil)
	e.Base.Status = &version.Status[string]{}
	e.List = func(context.Context) ([]string, error) { return versions, nil }
	e.Pick = func(c []string) (winner, newest string, ok bool) {
		return StableOrNewest(c, func(s string) string { return s }, nil)
	}
	e.Released = func(_ context.Context, v string) (time.Time, error) { return released[v], nil }

	return e
}

// pinnedAt returns a.yaml with its value pinned at v.
func pinnedAt(v string) *yaml.RNode {
	return yaml.MustParse("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n" +
		"  annotations:\n    config.kubernetes.io/path: a.yaml\n" +
		"data:\n  v: " + v + " # kpt-set: ${" + floorSource + "}\n")
}

// apply writes e's winner into item, the one file e targets.
func apply(t *testing.T, e *ListEngine[string], item *yaml.RNode) {
	t.Helper()

	e.Base.Index = krm.NewIndex([]*yaml.RNode{item})
	require.NoError(t, e.Apply([]*yaml.RNode{item}))
}

// valueOf returns the value a.yaml pins.
func valueOf(t *testing.T, item *yaml.RNode) string {
	t.Helper()

	v, err := item.Pipe(yaml.Lookup("data", "v"))
	require.NoError(t, err)

	return v.YNode().Value
}

var released = map[string]time.Time{
	ver100: cutoff.AddDate(0, -2, 0),
	ver110: cutoff.AddDate(0, 0, -1),
	ver120: cutoff.AddDate(0, 0, 1),
}

// The winner is the newest version published by the cutoff; the newer one is
// still reported as the latest, and recorded as passed over.
func TestOldEnough_PassesOverYoung(t *testing.T) {
	withCutoff(t, cutoff)

	e := floorEngine([]string{ver100, ver110, ver120}, released)
	require.NoError(t, e.CollectData(t.Context()))
	assert.Equal(t, ver110, e.Base.Status.Resolved.Value)
	assert.Equal(t, ver120, e.Base.Status.Latest.Value)
	assert.Contains(t, e.Base.Young, ver120)

	item := pinnedAt(ver100)
	apply(t, e, item)
	assert.Equal(t, ver110, valueOf(t, item))
	require.Len(t, e.Results(), 1)
	assert.Equal(t, map[string]string{
		ReasonTag: ReasonFloor, SourceTag: floorSource, SetterTag: floorSource, VersionTag: ver110,
		DetailTag: youngest, YoungTag: ver120, PublishedTag: youngestAt,
	}, e.Results()[0].Tags)
}

// A move to the newest version says so.
func TestReason_Newest(t *testing.T) {
	withCutoff(t, time.Time{})

	e := floorEngine([]string{ver100, ver110}, released)
	require.NoError(t, e.CollectData(t.Context()))

	item := pinnedAt(ver100)
	apply(t, e, item)
	require.Len(t, e.Results(), 1)
	assert.Equal(t, map[string]string{
		ReasonTag: ReasonNewest, SourceTag: floorSource, SetterTag: floorSource, VersionTag: ver110,
	}, e.Results()[0].Tags)
}

// Pins that stay are reported current at the version picked, with the newer one
// the floor passed over and its date: at that version, or at the newer one by hand.
func TestReason_Current(t *testing.T) {
	withCutoff(t, cutoff)

	for _, pin := range []string{ver110, ver120} {
		e := floorEngine([]string{ver100, ver110, ver120}, released)
		e.Base.Setters = []string{floorSource}
		e.Base.Name = "https://example.invalid/named-elsewhere"
		require.NoError(t, e.CollectData(t.Context()))

		item := pinnedAt(pin)
		apply(t, e, item)
		assert.Equal(t, pin, valueOf(t, item))
		require.Len(t, e.Results(), 1, pin)
		assert.Equal(t, map[string]string{
			ReasonTag: ReasonCurrent, SourceTag: e.Base.Name, SetterTag: floorSource,
			VersionTag: ver110, DetailTag: youngest, YoungTag: ver120,
			PublishedTag: youngestAt,
		}, e.Results()[0].Tags, pin)
	}
}

// With several versions passed over, a result names the newest of them.
func TestReason_NewestPassed(t *testing.T) {
	withCutoff(t, cutoff)

	e := floorEngine([]string{ver110, ver120, ver130}, pastFloorReleased)
	require.NoError(t, e.CollectData(t.Context()))
	require.Len(t, e.Base.Young, 2)

	apply(t, e, pinnedAt(ver110))
	require.Len(t, e.Results(), 1)
	assert.Equal(t, ver130, e.Results()[0].Tags[YoungTag])
	assert.Equal(t, "2026-12-11T00:00:00Z", e.Results()[0].Tags[PublishedTag])
}

// A target already pinned at a version the floor passed over keeps it, rather
// than move back to the older winner.
func TestOldEnough_KeepsYoungPin(t *testing.T) {
	withCutoff(t, cutoff)

	e := floorEngine([]string{ver100, ver110, ver120}, released)
	require.NoError(t, e.CollectData(t.Context()))

	item := pinnedAt(ver120)
	apply(t, e, item)
	assert.Equal(t, ver120, valueOf(t, item))
}

// With every version published after the cutoff, the source is held: no error,
// the pin as it was, and a warning that says why.
func TestOldEnough_HoldsWhenNoneQualifies(t *testing.T) {
	withCutoff(t, cutoff)

	e := floorEngine([]string{ver120}, released)
	require.NoError(t, e.CollectData(t.Context()))
	assert.True(t, e.Base.Status.Held)
	assert.Nil(t, e.Base.Status.Resolved)

	item := pinnedAt(ver100)
	apply(t, e, item)
	assert.Equal(t, ver100, valueOf(t, item))
	require.Len(t, e.Results(), 1)
	assert.Equal(t, framework.Warning, e.Results()[0].Severity)
	assert.Contains(t, e.Results()[0].Message, "held: 1.2.0")
	assert.Equal(t, map[string]string{
		ReasonTag: ReasonHeldFloor, SourceTag: floorSource, SetterTag: floorSource, VersionTag: "",
		DetailTag: youngest, YoungTag: ver120, PublishedTag: youngestAt,
	}, e.Results()[0].Tags)
}

// Without a cutoff, the floor does not apply, to a version with no known
// publication time either.
func TestOldEnough_NoFloor(t *testing.T) {
	withCutoff(t, time.Time{})

	e := floorEngine([]string{ver110, ver120}, released)
	require.NoError(t, e.CollectData(t.Context()))
	assert.Equal(t, ver120, e.Base.Status.Resolved.Value)

	e = floorEngine([]string{ver110, ver130}, released)
	require.NoError(t, e.CollectData(t.Context()))
	assert.Equal(t, ver130, e.Base.Status.Resolved.Value, "1.3.0 has no known time")
}

// PublishedBy counts a version from the moment it was published, and one with no
// date, the zero time or the start of Unix time, never.
func TestPublishedBy(t *testing.T) {
	for at, want := range map[time.Time]bool{
		cutoff.Add(-time.Second): true,
		cutoff:                   true,
		cutoff.Add(time.Second):  false,
		time.Unix(1, 0):          true,
		time.Unix(0, 0):          false,
		{}:                       false,
	} {
		assert.Equal(t, want, PublishedBy(at, cutoff), at)
	}
}

// noDate is the detail of a result when the floor passed over ver130, which
// released gives no date.
const noDate = ver130 + ", the newest, has no known publication date"

// A version with no known date is passed over for the newest one published by the
// cutoff, and the result names it without a date.
func TestOldEnough_PassesOverUndated(t *testing.T) {
	withCutoff(t, cutoff)

	for pin, want := range map[string]string{ver100: ver110, ver130: ver130} {
		e := floorEngine([]string{ver100, ver110, ver130}, released)
		require.NoError(t, e.CollectData(t.Context()))
		assert.Equal(t, ver110, e.Base.Status.Resolved.Value)

		item := pinnedAt(pin)
		apply(t, e, item)
		assert.Equal(t, want, valueOf(t, item), pin)
		require.Len(t, e.Results(), 1)
		assert.Equal(t, noDate, e.Results()[0].Tags[DetailTag])
		assert.Equal(t, ver130, e.Results()[0].Tags[YoungTag])
		assert.NotContains(t, e.Results()[0].Tags, PublishedTag)
	}
}

// With no version of a known date, the source is held for a reason of its own.
func TestOldEnough_HoldsUndated(t *testing.T) {
	withCutoff(t, cutoff)

	e := floorEngine([]string{ver130}, released)
	require.NoError(t, e.CollectData(t.Context()))
	assert.True(t, e.Base.Status.Held)

	item := pinnedAt(ver100)
	apply(t, e, item)
	assert.Equal(t, ver100, valueOf(t, item))
	require.Len(t, e.Results(), 1)
	assert.Equal(t, "["+floorSource+"] held: 1.3.0, its newest version, "+
		"has no known publication date", e.Results()[0].Message)
	assert.Equal(t, map[string]string{
		ReasonTag: ReasonHeldUndated, SourceTag: floorSource, SetterTag: floorSource, VersionTag: "",
		DetailTag: noDate, YoungTag: ver130,
	}, e.Results()[0].Tags)
}

// A held source names the newest version the floor dated, not a newer one that the
// policy leaves out and the floor never asked about.
func TestOldEnough_HeldBelowLatest(t *testing.T) {
	withCutoff(t, cutoff)

	e := floorEngine([]string{ver120, ver130}, released)
	e.Policy = &version.Policy{SemVer: &version.SemVer{Constraints: "< " + ver130}}
	require.NoError(t, e.CollectData(t.Context()))
	assert.True(t, e.Base.Status.Held)
	assert.Equal(t, ver130, e.Base.Status.Latest.Value)

	apply(t, e, pinnedAt(ver100))
	require.Len(t, e.Results(), 1)
	assert.Contains(t, e.Results()[0].Message, "held: 1.2.0, its newest version, was published")
	assert.Equal(t, youngest, e.Results()[0].Tags[DetailTag])
}

// A publication time that cannot be read fails the run.
func TestOldEnough_ReleasedError(t *testing.T) {
	withCutoff(t, cutoff)

	e := floorEngine([]string{ver120}, released)
	e.Released = func(context.Context, string) (time.Time, error) {
		return time.Time{}, errors.New("rate limited")
	}
	assert.ErrorContains(t, e.CollectData(t.Context()), "release time of 1.2.0: rate limited")
}

// A target keeps a passed-over version whatever form its setter writes it in,
// such as an image's name:tag@digest, and only its own engine's setters count.
func TestKeeps_EverySetterForm(t *testing.T) {
	e := &BaseEngine[string]{Name: floorSource, Young: map[string]time.Time{ver120: cutoff}}
	for value, want := range map[string]bool{
		ver120:                              true,
		ver120 + "@sha256:aa":               true,
		"example.invalid/a:" + ver120:       true,
		"example.invalid/a:1.2.0@sha256:aa": true,
		"example.invalid/a:" + ver110:       false,
		"example.invalid/a:11.2.0":          false,
	} {
		node := yaml.MustParse("v: " + value + " # kpt-set: ${" + floorSource + "?name:tag@digest}\n")
		assert.Equal(t, want, e.keeps(pinnedScalars(node)), value)
	}

	other := yaml.MustParse("v: " + ver120 + " # kpt-set: ${https://example.invalid/b}\n")
	assert.False(t, e.keeps(pinnedScalars(other)), "another engine's setter")
}

// vulnerable returns a Vulnerable that reports known, by version.
func vulnerable(
	known map[string][]string,
) func(context.Context, []string) (map[string][]string, error) {
	return func(_ context.Context, versions []string) (map[string][]string, error) {
		out := map[string][]string{}

		for _, v := range versions {
			if ids := known[v]; ids != nil {
				out[v] = ids
			}
		}

		return out, nil
	}
}

// pastFloorReleased has two versions after the cutoff, so the exception has an
// oldest one to choose.
var pastFloorReleased = map[string]time.Time{
	ver110: cutoff.AddDate(0, 0, -1),
	ver120: cutoff.AddDate(0, 0, 1),
	ver130: cutoff.AddDate(0, 0, 2),
}

// A winner with a vulnerability a younger version fixes moves past the floor to
// the oldest version that fixes it, with a warning that names it; a vulnerability
// the newest version still has is no reason to move, nor one to stay.
func TestPastFloor(t *testing.T) {
	for _, c := range []struct {
		name  string
		known map[string][]string
		want  string
	}{
		{"no vulnerability", nil, ver110},
		{"only the younger ones have any", map[string][]string{ver120: {"A"}}, ver110},
		{"fixed in the oldest young", map[string][]string{ver110: {"A"}}, ver120},
		{"fixed only in the newest", map[string][]string{ver110: {"A"}, ver120: {"A"}}, ver130},
		{"unfixed everywhere", map[string][]string{ver110: {"A"}, ver120: {"A"}, ver130: {"A"}}, ver110},
		{"unfixed beside a fix", map[string][]string{
			ver110: {"A", "B"}, ver120: {"B"}, ver130: {"B"},
		}, ver120},
	} {
		t.Run(c.name, func(t *testing.T) {
			withCutoff(t, cutoff)

			e := floorEngine([]string{ver110, ver120, ver130}, pastFloorReleased)
			e.Vulnerable = vulnerable(c.known)
			require.NoError(t, e.CollectData(t.Context()))
			assert.Equal(t, c.want, e.Base.Status.Resolved.Value)

			if c.want != ver110 {
				require.Len(t, e.Results(), 1)
				assert.Contains(t, e.Results()[0].Message, c.want+" skips the release-age floor")
				assert.Equal(t, ReasonVulnerability, e.Base.Why.Kind)
				assert.Contains(t, e.Base.Why.Detail, "which "+c.want+" fixes")
			}
		})
	}
}

// A fix with no known date skips the floor as a young one does: the vulnerability
// database names it, whenever it came out.
func TestPastFloor_UndatedFix(t *testing.T) {
	withCutoff(t, cutoff)

	e := floorEngine([]string{ver110, ver130}, released)
	e.Vulnerable = vulnerable(map[string][]string{ver110: {"A"}})
	require.NoError(t, e.CollectData(t.Context()))
	assert.Equal(t, ver130, e.Base.Status.Resolved.Value)
}

// A target pinned at a vulnerable version the floor passed over moves to the
// fixing one; one pinned at a newer version keeps it.
func TestPastFloor_YoungPins(t *testing.T) {
	withCutoff(t, cutoff)

	for pin, want := range map[string]string{ver120: ver130, ver130: ver130} {
		e := floorEngine([]string{ver110, ver120, ver130}, pastFloorReleased)
		e.Vulnerable = vulnerable(map[string][]string{ver110: {"A"}, ver120: {"A"}})
		require.NoError(t, e.CollectData(t.Context()))

		item := pinnedAt(pin)
		apply(t, e, item)
		assert.Equal(t, want, valueOf(t, item), pin)
	}
}

// A source whose publisher withdrew every version is held, with what the publisher
// says of it, and any other failure to list it fails.
func TestCollectData_HoldsWithdrawn(t *testing.T) {
	const gone = "every version is deprecated: use b"

	e := floorEngine(nil, nil)
	e.List = func(context.Context) ([]string, error) {
		return nil, fmt.Errorf("read a: %w", &version.WithdrawnError{Detail: gone})
	}
	require.NoError(t, e.CollectData(t.Context()))

	item := pinnedAt(ver100)
	apply(t, e, item)
	assert.Equal(t, ver100, valueOf(t, item))
	require.Len(t, e.Results(), 1)
	assert.Equal(t, "["+floorSource+"] held: "+gone, e.Results()[0].Message)
	assert.Equal(t, framework.Warning, e.Results()[0].Severity)
	assert.Equal(t, map[string]string{
		ReasonTag: ReasonHeldAllWithdrawn, SourceTag: floorSource, SetterTag: floorSource,
		VersionTag: "", DetailTag: gone,
	}, e.Results()[0].Tags)

	e = floorEngine(nil, nil)
	require.ErrorContains(t, e.CollectData(t.Context()), "no version of 0 candidates is selectable")

	e.List = func(context.Context) ([]string, error) { return nil, errors.New("refused") }
	require.ErrorContains(t, e.CollectData(t.Context()), "refused")
	assert.False(t, e.Base.Status.Held)
}

// A filter that leaves none of a source's versions fails, and holds nothing.
func TestCollectData_FilterMatchesNone(t *testing.T) {
	e := floorEngine([]string{ver100, ver110}, released)
	e.Filter = &version.Filter{Equals: &version.Equals{Value: ver130}}
	require.ErrorContains(t, e.CollectData(t.Context()), "no version of 0 candidates is selectable")
	assert.False(t, e.Base.Status.Held)
}
