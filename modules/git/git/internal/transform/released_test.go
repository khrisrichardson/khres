// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/git/git/internal/providertest"
	"github.com/khrisrichardson/khres/modules/git/git/internal/transform"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
)

// cutoff is the release-age floor's cutoff in these tests; young is after it,
// old before.
var (
	cutoff = time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	young  = cutoff.Add(time.Hour)
	old    = cutoff.Add(-time.Hour)
)

const (
	hashOld   = "1111111111111111111111111111111111111111"
	hashYoung = "2222222222222222222222222222222222222222"
)

// fakeDater dates references by name and walks a branch back to before.
type fakeDater struct {
	released map[string]time.Time
	before   *plumbing.Reference
	passed   map[string]time.Time
	err      error
	asked    []string
}

func (d *fakeDater) Released(_ context.Context, ref *plumbing.Reference) (time.Time, error) {
	d.asked = append(d.asked, ref.Name().Short())

	return d.released[ref.Name().Short()], nil
}

func (d *fakeDater) Before(
	_ context.Context, ref *plumbing.Reference, _ time.Time,
) (*plumbing.Reference, map[string]time.Time, error) {
	d.asked = append(d.asked, ref.Name().Short())

	return d.before, d.passed, d.err
}

// floorEngine returns an engine for gt over refs, dated by d, under the floor.
func floorEngine(
	t *testing.T, gt *v1alpha1.Transformer, d *fakeDater, refs ...*plumbing.Reference,
) *transform.GitEngine {
	t.Helper()
	t.Setenv(ktransform.ReleasedBeforeEnv, cutoff.Format(time.RFC3339))

	lister := new(providertest.MockLister)
	lister.On("List", mock.Anything, mock.Anything).Return(refs, nil)

	e := transform.NewGitEngine(gt, krm.NewIndex(nil))
	e.Lister, e.Dater = lister, d

	return e
}

// pinnedTo returns a Transformer pinned to the reference of type refType named name.
func pinnedTo(refType, name string) *v1alpha1.Transformer {
	gt := &v1alpha1.Transformer{}
	gt.Name = "https://" + invalidHost + "/a.git"
	gt.Spec.GitRepository = &v1alpha1.GitRepository{
		Ref: &v1alpha1.GitRef{Type: refType, Name: name},
	}

	return gt
}

func TestFloor_PassesOverYoungTag(t *testing.T) {
	d := &fakeDater{released: map[string]time.Time{tagV110: young, tagV100: old}}
	e := floorEngine(t, v1alpha1.NewVirtualTransformer("https://"+invalidHost+"/a.git"), d,
		providertest.NewRef("refs/tags/"+tagV110, hashYoung),
		providertest.NewRef("refs/tags/"+tagV100, hashOld))

	require.NoError(t, e.CollectData(context.Background()))
	assert.Equal(t, tagV100, e.Base.Status.Resolved.Value)
	assert.Equal(t, tagV110, e.Base.Status.Latest.Value)
	assert.Contains(t, e.Base.Young, tagV110)
}

func TestFloor_HoldsWhenEveryTagIsYoung(t *testing.T) {
	d := &fakeDater{released: map[string]time.Time{tagV110: young, tagV100: young}}
	e := floorEngine(t, v1alpha1.NewVirtualTransformer("https://"+invalidHost+"/a.git"), d,
		providertest.NewRef("refs/tags/"+tagV110, hashYoung),
		providertest.NewRef("refs/tags/"+tagV100, hashOld))

	require.NoError(t, e.CollectData(context.Background()))
	assert.True(t, e.Base.Status.Held)
	assert.Nil(t, e.Base.Status.Resolved)
}

// TestFloor_PrefixedTags passes over a young tag whose version the engine reads
// out of its name, so the version it writes is not the tag's name.
func TestFloor_PrefixedTags(t *testing.T) {
	d := &fakeDater{released: map[string]time.Time{
		"chart-4.12.0": young, "chart-4.11.0": old,
	}}
	e := floorEngine(t, v1alpha1.NewVirtualTransformer("https://"+invalidHost+"/a.git"), d,
		providertest.NewRef("refs/tags/chart-4.12.0", hashYoung),
		providertest.NewRef("refs/tags/chart-4.11.0", hashOld))

	require.NoError(t, e.CollectData(context.Background()))
	assert.Equal(t, "4.11.0", e.Base.Status.Resolved.Value)
	assert.Equal(t, "chart-4.11.0", e.Base.Status.Resolved.Data.Ref.Name().Short())
}

// TestFloor_Branch moves a branch's pin back to the commit the walk finds, under
// the branch's name, and records the commits it passed over.
func TestFloor_Branch(t *testing.T) {
	gt := pinnedTo(refBranch, "main")
	d := &fakeDater{
		before: providertest.NewRef("refs/heads/main", hashOld),
		passed: map[string]time.Time{hashYoung: young},
	}
	e := floorEngine(t, gt, d, providertest.NewRef("refs/heads/main", hashYoung))

	require.NoError(t, e.CollectData(context.Background()))
	assert.Equal(t, "main", e.Base.Status.Resolved.Value)
	assert.Equal(t, hashOld, e.Base.Status.Resolved.Data.Ref.Hash().String())
	assert.Contains(t, e.Base.Young, hashYoung)
}

// TestFloor_BranchNewestPassed names the branch's head as the newest version when
// the walk passes over several commits, however many are younger than the pin's.
func TestFloor_BranchNewestPassed(t *testing.T) {
	passed := map[string]time.Time{hashYoung: young}
	for i := range 32 {
		passed[fmt.Sprintf("%040x", i)] = cutoff.Add(time.Duration(i+1) * time.Minute)
	}

	e := floorEngine(t, pinnedTo(refBranch, "main"), &fakeDater{
		before: providertest.NewRef("refs/heads/main", hashOld), passed: passed,
	}, providertest.NewRef("refs/heads/main", hashYoung))

	require.NoError(t, e.CollectData(context.Background()))
	assert.Equal(t, ktransform.Reason{
		Kind:   ktransform.ReasonFloor,
		Detail: hashYoung + ", the newest, was published 2026-12-09",
	}, e.Base.Why)
	assert.Len(t, e.Base.Young, len(passed), "every commit passed over keeps a pin at it")
}

func TestFloor_BranchHeld(t *testing.T) {
	gt := pinnedTo(refBranch, "main")
	d := &fakeDater{passed: map[string]time.Time{hashYoung: young}, err: ktransform.ErrNoneOldEnough}
	e := floorEngine(t, gt, d, providertest.NewRef("refs/heads/main", hashYoung))

	require.NoError(t, e.CollectData(context.Background()))
	assert.True(t, e.Base.Status.Held)
	assert.Equal(t, young, e.Base.Young["main"])

	item := yaml.MustParse("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n" +
		"  annotations:\n    config.kubernetes.io/path: a.yaml\ndata:\n" +
		"  v: main # kpt-set: ${https://" + invalidHost + "/a.git}\n")
	e.Base.Index = krm.NewIndex([]*yaml.RNode{item})
	require.NoError(t, e.Apply([]*yaml.RNode{item}))
	require.Len(t, e.Results(), 1)
	assert.Contains(t, e.Results()[0].Message, "held: main, its newest version, was published")
}

// TestFloor_PinnedTag leaves a tag pinned by name alone: its name says which one.
func TestFloor_PinnedTag(t *testing.T) {
	gt := pinnedTo(refTag, tagV100)
	d := &fakeDater{released: map[string]time.Time{tagV100: young}}
	e := floorEngine(t, gt, d, providertest.NewRef("refs/tags/"+tagV100, hashYoung))

	require.NoError(t, e.CollectData(context.Background()))
	assert.Equal(t, tagV100, e.Base.Status.Resolved.Value)
	assert.Empty(t, d.asked)
}

// TestFloor_BranchKeepsNewerPin writes the walked-back commit over an older pin,
// and keeps a pin already at a commit the walk passed over.
func TestFloor_BranchKeepsNewerPin(t *testing.T) {
	for pin, want := range map[string]string{
		"0000000000000000000000000000000000000000": hashOld,
		hashYoung: hashYoung,
	} {
		d := &fakeDater{
			before: providertest.NewRef("refs/heads/main", hashOld),
			passed: map[string]time.Time{hashYoung: young},
		}
		item := yaml.MustParse("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n" +
			"  annotations:\n    config.kubernetes.io/path: a.yaml\ndata:\n" +
			"  v: main@sha1:" + pin + " # kpt-set: ${https://" + invalidHost + "/a.git}" +
			"@sha1:${https://" + invalidHost + "/a.git?ref/hash/string}\n")
		e := floorEngine(t, pinnedTo(refBranch, "main"), d,
			providertest.NewRef("refs/heads/main", hashYoung))
		e.Base.Index = krm.NewIndex([]*yaml.RNode{item})

		require.NoError(t, e.CollectData(context.Background()))
		require.NoError(t, e.Apply([]*yaml.RNode{item}))
		got, err := item.Pipe(yaml.Lookup("data", "v"))
		require.NoError(t, err)
		assert.Equal(t, "main@sha1:"+want, got.YNode().Value, pin)
	}
}

// TestFloor_MutableTags leaves a tag its publisher moves on purpose to move.
func TestFloor_MutableTags(t *testing.T) {
	gt := v1alpha1.NewVirtualTransformer("https://" + invalidHost + "/a.git")
	gt.Spec.MutableTags = true
	d := &fakeDater{released: map[string]time.Time{tagV110: young, tagV100: old}}
	e := floorEngine(t, gt, d,
		providertest.NewRef("refs/tags/"+tagV110, hashYoung),
		providertest.NewRef("refs/tags/"+tagV100, hashOld))

	require.NoError(t, e.CollectData(context.Background()))
	assert.Equal(t, tagV110, e.Base.Status.Resolved.Value)
	assert.Empty(t, d.asked)
}
