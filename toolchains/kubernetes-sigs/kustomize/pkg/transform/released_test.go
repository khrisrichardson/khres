// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

const floorSource = "https://example.invalid/a"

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
}

// Without a cutoff, or for a version whose publication time is unknown, the
// floor does not apply.
func TestOldEnough_NoFloor(t *testing.T) {
	withCutoff(t, time.Time{})
	e := floorEngine([]string{ver110, ver120}, released)
	require.NoError(t, e.CollectData(t.Context()))
	assert.Equal(t, ver120, e.Base.Status.Resolved.Value)

	withCutoff(t, cutoff)
	e = floorEngine([]string{ver110, "1.3.0"}, released)
	require.NoError(t, e.CollectData(t.Context()))
	assert.Equal(t, "1.3.0", e.Base.Status.Resolved.Value, "1.3.0 has no known time")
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
