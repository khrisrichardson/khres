// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"errors"
	"regexp"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version/policy"
)

const engineRepo = "https://github.com/org/repo"

// engineManifest has a full-value setter and a partial semver setter on the same engine.
const engineManifest = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: app
  namespace: prod
  annotations:
    config.kubernetes.io/path: app.yaml
spec:
  image: nginx:1.0.0 # kpt-set: nginx:${https://github.com/org/repo}
  line: "1.0" # kpt-set: ${https://github.com/org/repo?semver/major.minor}
  tag: old
`

// stubPolicy is a policy.Selector that returns fixed values and records its input.
type stubPolicy struct {
	winner, latest *version.Version[string]
	err            error
	calls          int
	gotRe          *regexp.Regexp
}

func (s *stubPolicy) Apply(
	_ []string, re *regexp.Regexp,
) (winner, latest *version.Version[string], err error) {
	s.calls++
	s.gotRe = re

	return s.winner, s.latest, s.err
}

func sv(t *testing.T, v string) *version.Version[string] {
	t.Helper()

	parsed, err := semver.NewVersion(v)
	require.NoError(t, err)

	return &version.Version[string]{Value: v, SemVer: parsed, Data: v}
}

func newEngine(t *testing.T) (*BaseEngine[string], []*yaml.RNode) {
	t.Helper()

	items := []*yaml.RNode{yaml.MustParse(engineManifest)}

	return &BaseEngine[string]{
		Name:      engineRepo,
		Index:     krm.NewIndex(items),
		Selectors: []krm.TargetSelector{{Path: "app.yaml"}},
		Status:    &version.Status[string]{Candidates: []string{"a"}},
	}, items
}

func TestProcess_ResolvesAndAppliesSetters(t *testing.T) {
	e, items := newEngine(t)
	pol := &stubPolicy{winner: sv(t, "1.2.3"), latest: sv(t, "1.2.3")}
	e.SelectionPolicy = pol
	re := regexp.MustCompile(`.*`)

	require.NoError(t, e.Process(items, re))

	assert.Equal(t, 1, pol.calls)
	assert.Same(t, re, pol.gotRe, "the filter regex is passed to the policy")
	assert.Equal(t, "1.2.3", e.Status.Resolved.Value)

	out := items[0].MustString()
	assert.Contains(t, out, "image: nginx:1.2.3")
	assert.Contains(t, out, `line: "1.2"`)

	res := e.Results()
	require.Len(t, res, 1)
	assert.Equal(t, "["+engineRepo+"] updated to 1.2.3", res[0].Message)
	assert.Equal(t, framework.Info, res[0].Severity)
	assert.Equal(t, "app.yaml", res[0].File.Path)
	assert.Equal(t, &yaml.ResourceIdentifier{
		APIVersion: "apps/v1", Kind: "Deployment",
		Name: "app", Namespace: "prod",
	}, res[0].ResourceRef)
}

func TestProcess_NewerLatestIsWarning(t *testing.T) {
	e, items := newEngine(t)
	e.SelectionPolicy = &stubPolicy{winner: sv(t, "1.2.3"), latest: sv(t, "2.0.0")}

	require.NoError(t, e.Process(items, nil))

	res := e.Results()
	require.Len(t, res, 1)
	assert.Equal(t, framework.Warning, res[0].Severity)
	assert.Contains(t, res[0].Message, "updated to 1.2.3 (latest available: 2.0.0)")
	assert.Equal(t, "2.0.0", e.Status.Latest.Value)
}

func TestProcess_LatestWithoutSemVerIsInfo(t *testing.T) {
	e, items := newEngine(t)
	e.SelectionPolicy = &stubPolicy{
		winner: sv(t, "1.2.3"),
		latest: &version.Version[string]{Value: "nightly"},
	}

	require.NoError(t, e.Process(items, nil))

	require.Len(t, e.Results(), 1)
	assert.Equal(t, framework.Info, e.Results()[0].Severity)
}

func TestProcess_PreResolvedSkipsPolicy(t *testing.T) {
	e, items := newEngine(t)
	pol := &stubPolicy{err: errors.New("must not be called")}
	e.SelectionPolicy = pol
	e.Status.Resolved = sv(t, "1.0.0")

	require.NoError(t, e.Process(items, nil))

	assert.Zero(t, pol.calls)
	require.Len(t, e.Results(), 1, "nothing changed, and the result says so")
	assert.Equal(t, map[string]string{
		ReasonTag: ReasonCurrent, SourceTag: engineRepo, SetterTag: engineRepo, VersionTag: "1.0.0",
	}, e.Results()[0].Tags)
	assert.Equal(t, framework.Info, e.Results()[0].Severity)
}

func TestProcess_PathOverridesApplied(t *testing.T) {
	e, items := newEngine(t)
	e.Paths = []string{"spec.tag"}
	e.Status.Resolved = &version.Version[string]{Value: "v9"}

	require.NoError(t, e.Process(items, nil))

	assert.Contains(t, items[0].MustString(), "tag: v9")

	e, items = newEngine(t)
	e.Setters = []string{"other"}
	e.Paths = []string{"spec.tag"}
	e.Status.Resolved = &version.Version[string]{Value: "v9"}

	require.NoError(t, e.Process(items, nil))
	assert.Empty(t, e.Results(), "an engine with no pin in its targets calls none current")
}

// An engine with no resource to target has nothing to write, so it does nothing.
func TestProcess_NoTargets(t *testing.T) {
	e, items := newEngine(t)
	e.SelectionPolicy = &stubPolicy{winner: sv(t, "9.9.9")}
	e.Selectors = []krm.TargetSelector{{Path: "other.yaml"}}
	before := items[0].MustString()

	require.NoError(t, e.Process(items, nil))

	assert.Equal(t, before, items[0].MustString())
	assert.Nil(t, e.Status.Resolved)
	assert.Empty(t, e.Results())
}

// An engine with a target but no version to write fails, and changes nothing: a pin
// left as it is would read as current while it goes stale.
func TestProcess_UnresolvedFails(t *testing.T) {
	tests := []struct {
		name  string
		setup func(e *BaseEngine[string], pol *stubPolicy)
	}{
		{
			name: "no selection policy",
			setup: func(e *BaseEngine[string], _ *stubPolicy) {
				e.SelectionPolicy = nil
			},
		},
		{
			name: "no candidates",
			setup: func(e *BaseEngine[string], _ *stubPolicy) {
				e.Status.Candidates = nil
			},
		},
		{
			name: "policy error",
			setup: func(_ *BaseEngine[string], pol *stubPolicy) {
				pol.err = errors.New("bad constraint")
			},
		},
		{
			name:  "policy finds no winner",
			setup: func(_ *BaseEngine[string], pol *stubPolicy) { pol.winner = nil },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, items := newEngine(t)
			pol := &stubPolicy{winner: sv(t, "9.9.9")}
			e.SelectionPolicy = pol
			tt.setup(e, pol)

			before := items[0].MustString()

			require.Error(t, e.Process(items, nil))

			assert.Equal(t, before, items[0].MustString())
			assert.Nil(t, e.Status.Resolved)
			assert.Empty(t, e.Results())
		})
	}
}

func TestProcess_WithRealSemVerPolicy(t *testing.T) {
	e, items := newEngine(t)
	e.Status.Candidates = []string{tagV110, "v1.4.2", "v2.0.0", "garbage"}
	e.SelectionPolicy = policy.New[string](
		&version.Policy{SemVer: &version.SemVer{Constraints: "^1"}},
		func(s string) string { return s },
	)

	require.NoError(t, e.Process(items, nil))

	assert.Equal(t, "v1.4.2", e.Status.Resolved.Value)
	assert.Equal(t, "v2.0.0", e.Status.Latest.Value)

	out := items[0].MustString()
	assert.Contains(t, out, "image: nginx:v1.4.2")
	assert.Contains(t, out, `line: "1.4"`)
	require.Len(t, e.Results(), 1)
	assert.Equal(t, framework.Warning, e.Results()[0].Severity)
}

func TestResolve(t *testing.T) {
	tests := []struct {
		name         string
		status       *version.Status[string]
		pol          *stubPolicy
		nilPolicy    bool
		wantResolved string
		wantCalls    int
	}{
		{
			name:         "success stores winner and latest",
			status:       &version.Status[string]{Candidates: []string{"x"}},
			pol:          &stubPolicy{},
			wantResolved: "1.0.0",
			wantCalls:    1,
		},
		{
			name:      "nil policy",
			status:    &version.Status[string]{Candidates: []string{"x"}},
			nilPolicy: true,
		},
		{name: "nil status", pol: &stubPolicy{}},
		{name: "no candidates", status: &version.Status[string]{}, pol: &stubPolicy{}},
		{
			name:      "policy error",
			status:    &version.Status[string]{Candidates: []string{"x"}},
			pol:       &stubPolicy{err: errors.New("boom")},
			wantCalls: 1,
		},
		{
			name:      "no winner",
			status:    &version.Status[string]{Candidates: []string{"x"}},
			pol:       &stubPolicy{},
			wantCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.wantResolved != "" {
				tt.pol.winner = sv(t, tt.wantResolved)
				tt.pol.latest = sv(t, "2.0.0")
			}

			e := &BaseEngine[string]{Name: "eng", Status: tt.status}
			if !tt.nilPolicy {
				e.SelectionPolicy = tt.pol
			}

			err := e.Resolve(nil)
			if tt.wantResolved == "" {
				require.Error(t, err, "nothing selectable is an error, not a silent skip")
			} else {
				require.NoError(t, err)
			}

			if tt.pol != nil {
				assert.Equal(t, tt.wantCalls, tt.pol.calls)
			}

			if tt.wantResolved == "" {
				if tt.status != nil {
					assert.Nil(t, tt.status.Resolved)
				}

				return
			}

			assert.Equal(t, tt.wantResolved, e.Status.Resolved.Value)
			assert.Equal(t, "2.0.0", e.Status.Latest.Value)
		})
	}
}

func TestRecordResult(t *testing.T) {
	e := &BaseEngine[string]{Name: "my-engine"}
	node := yaml.MustParse(engineManifest)

	e.RecordResult("node scoped", framework.Error, node)
	e.RecordResult("global", framework.Warning, nil)

	res := e.Results()
	require.Len(t, res, 2)

	assert.Equal(t, "node scoped", res[0].Message)
	assert.Equal(t, framework.Error, res[0].Severity)
	assert.Equal(t, "app.yaml", res[0].File.Path)
	assert.Equal(t, "app", res[0].ResourceRef.Name)
	assert.Equal(t, "prod", res[0].ResourceRef.Namespace)
	assert.Equal(t, "Deployment", res[0].ResourceRef.Kind)
	assert.Equal(t, "apps/v1", res[0].ResourceRef.APIVersion)

	assert.Equal(t, "global", res[1].Message)
	assert.Equal(t, framework.Warning, res[1].Severity)
	assert.Nil(t, res[1].File)
	assert.Equal(t, &yaml.ResourceIdentifier{Name: "my-engine"},
		res[1].ResourceRef)
}

func TestResults_EmptyByDefault(t *testing.T) {
	assert.Empty(t, (&BaseEngine[string]{}).Results())
}
