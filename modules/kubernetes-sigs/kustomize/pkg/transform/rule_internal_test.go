// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
)

const (
	ruledTool  = "https://example.invalid/tool"
	ruledOther = "https://example.invalid/other"
	// ver130rc is a pre-release newer than every release the tests list.
	ver130rc = "1.3.0-rc.1"
)

// ruledKind returns a kind whose every source has versions, each published when
// released says, and an explicit Transformer of any name.
func ruledKind(versions []string) *Kind {
	source := func(url string, idx *krm.Index) *ListEngine[string] {
		e := floorEngine(versions, released)
		e.Name, e.Base.Name, e.Base.Selectors, e.Base.Index = url, url, nil, idx

		return e
	}

	return &Kind{
		APIVersion: kindAPIVersion,
		Hosts:      []string{kindHost},
		Signature:  regexp.MustCompile(`\$\{(https://[^}?@]+)(?:[?@][^}]+)?\}`),
		Explicit: func(_ *framework.ResourceList, item *yaml.RNode, idx *krm.Index) (Engine, bool) {
			e := source(ruledTool, idx)
			e.Base.Setters = []string{item.GetName()}

			return e, true
		},
		Discovered: func(setterURL string, idx *krm.Index) (Engine, string, error) {
			return source(setterURL, idx), setterURL, nil
		},
	}
}

// reported runs k over a file that pins a tool at version, and returns the tags of
// the result about it and the version it leaves it at.
func reported(t *testing.T, k *Kind, at string) (tags map[string]string, left string) {
	t.Helper()

	pin := yaml.MustParse("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n" +
		"  annotations:\n    config.kubernetes.io/path: a.yaml\ndata:\n" +
		"  tool: " + at + " # kpt-set: ${" + ruledTool + "}\n")
	rl := &framework.ResourceList{Items: []*yaml.RNode{pin}}
	require.NoError(t, k.Process(context.Background(), rl))
	require.Len(t, rl.Results, 1)

	v, err := pin.Pipe(yaml.Lookup("data", "tool"))
	require.NoError(t, err)

	return rl.Results[0].Tags, v.YNode().Value
}

// A pin whose rule does not allow the version its source's default picks is reported as
// held from it, or as moved with that said, and one at that version as current.
func TestUpdateRules_HeldFrom(t *testing.T) {
	const outside = ", the newest, is outside its update policy"

	below := `{"allowedVersions": "< 1.2.0"}`

	for name, c := range map[string]struct {
		rule, at, left        string
		reason, detail, young string
	}{
		"at the newest it allows": {
			below, ver110, ver110, ReasonHeldPolicy, ver120 + outside + ", < 1.2.0", ver120,
		},
		"behind it": {below, ver100, ver110, ReasonNewest, ver120 + outside + ", < 1.2.0", ""},
		"it allows none": {
			`{"allowedVersions": "~1.4.0"}`, ver100, ver100, ReasonHeldPolicy,
			ver120 + outside + ", ~1.4.0", ver120,
		},
		"held": {
			`{"held": true}`, ver100, ver100, ReasonHeldPolicy, ver120 + outside, ver120,
		},
		"held at the newest": {`{"held": true}`, ver120, ver120, ReasonCurrent, "", ""},
		"it allows the newest": {
			`{"allowedVersions": "~1.2.0"}`, ver120, ver120, ReasonCurrent, "", "",
		},
		"pre-releases": {`{"preReleases": true}`, ver130rc, ver130rc, ReasonCurrent, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(UpdateRulesEnv, `{"`+ruledTool+`": `+c.rule+`}`)

			tags, left := reported(t, ruledKind([]string{ver100, ver110, ver120, ver130rc}), c.at)
			assert.Equal(t, c.left, left)
			assert.Equal(t, c.reason, tags[ReasonTag])
			assert.Equal(t, c.detail, tags[DetailTag])
			assert.Equal(t, c.young, tags[YoungTag])
		})
	}
}

// A range of a pin's minor version, as one with no stated policy has, takes the patch
// of a patch, a minor and a major release, and stays at the minor's newest.
func TestUpdateRules_PatchesOnly(t *testing.T) {
	const patch, major = "1.0.1", "2.0.0"

	t.Setenv(UpdateRulesEnv, `{"`+ruledTool+`": {"allowedVersions": "~1.0.0"}}`)

	for at, reason := range map[string]string{ver100: ReasonNewest, patch: ReasonHeldPolicy} {
		tags, left := reported(t, ruledKind([]string{ver100, patch, ver110, major}), at)
		assert.Equal(t, patch, left)
		assert.Equal(t, reason, tags[ReasonTag])
		assert.Contains(t, tags[DetailTag], major)
	}
}

// A version the rule allows that the floor holds back is what the pin waits for, so it
// is the one reported.
func TestUpdateRules_FloorFirst(t *testing.T) {
	withCutoff(t, cutoff.AddDate(0, 0, -30))
	t.Setenv(UpdateRulesEnv, `{"`+ruledTool+`": {"allowedVersions": "< 1.2.0"}}`)

	tags, left := reported(t, ruledKind([]string{ver110, ver120}), ver100)
	assert.Equal(t, ver100, left)
	assert.Equal(t, ReasonHeldFloor, tags[ReasonTag])
	assert.Equal(t, ver110, tags[YoungTag])

	withCutoff(t, cutoff)
	t.Setenv(UpdateRulesEnv, `{"`+ruledTool+`": {"allowedVersions": "< 1.3.0"}}`)

	tags, left = reported(t, ruledKind([]string{ver100, ver110, ver120, "1.3.0"}), ver100)
	assert.Equal(t, ver110, left)
	assert.Equal(t, ReasonFloor, tags[ReasonTag])
	assert.Contains(t, tags[DetailTag], ver120)
}

// A held source has resolved no version, whether or not its pins are at the newest.
func TestUpdateRules_HeldResolvesNone(t *testing.T) {
	e := floorEngine([]string{ver100, ver110}, released)
	require.NoError(t, e.Follow(&UpdateRule{Held: true}))
	require.NoError(t, e.CollectData(context.Background()))
	apply(t, e, pinnedAt(ver110))

	assert.True(t, e.Base.Status.Held)
	assert.Nil(t, e.Base.Status.Resolved)
}

// moved runs k over a file that pins two tools at 1.0.0, and extra, and returns the
// versions it leaves them at.
func moved(t *testing.T, k *Kind, extra ...*yaml.RNode) (tool, other string, err error) {
	t.Helper()

	pins := yaml.MustParse("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n" +
		"  annotations:\n    config.kubernetes.io/path: a.yaml\ndata:\n" +
		"  tool: " + ver100 + " # kpt-set: ${" + ruledTool + "}\n" +
		"  other: " + ver100 + " # kpt-set: ${" + ruledOther + "}\n")

	err = k.Process(context.Background(),
		&framework.ResourceList{Items: append(extra, pins)})

	at := func(key string) string {
		v, lookupErr := pins.Pipe(yaml.Lookup("data", key))
		require.NoError(t, lookupErr)

		return v.YNode().Value
	}

	return at("tool"), at("other"), err
}

// A rule holds the source its setter names and no other, whatever part of the version
// the setter writes, and without one, or without the variable, a source keeps its
// default.
func TestUpdateRules(t *testing.T) {
	versions := []string{ver100, ver110, ver120, ver130rc}

	for name, c := range map[string]struct {
		rules       string
		tool, other string
	}{
		"no variable":  {"", ver120, ver120},
		"no rule":      {"{}", ver120, ver120},
		"any version":  {`{"` + ruledTool + `": {"allowedVersions": "*"}}`, ver120, ver120},
		"nothing said": {`{"` + ruledTool + `": {}}`, ver120, ver120},
		"a range":      {`{"` + ruledTool + `": {"allowedVersions": "< 1.2.0"}}`, ver110, ver120},
		"a part": {
			`{"` + ruledTool + `?semver/minor": {"allowedVersions": "< 1.2.0"}}`, ver110, ver120,
		},
		"pre-releases": {
			`{"` + ruledTool + `": {"allowedVersions": "*", "preReleases": true}}`, ver130rc, ver120,
		},
		"a cutoff": {
			`{"` + ruledTool + `": {"releasedBefore": "` + cutoff.Format(time.RFC3339) + `"}}`,
			ver110, ver120,
		},
		"another kind's": {
			`{"https://elsewhere.invalid/tool": {"allowedVersions": "< 1.2.0"}}`, ver120, ver120,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(UpdateRulesEnv, c.rules)

			tool, other, err := moved(t, ruledKind(versions))
			require.NoError(t, err)
			assert.Equal(t, c.tool, tool)
			assert.Equal(t, c.other, other)
		})
	}
}

// A rule's cutoff takes the place of the run's, for its source alone.
func TestUpdateRules_OwnCutoff(t *testing.T) {
	withCutoff(t, cutoff)
	t.Setenv(UpdateRulesEnv, `{"`+ruledTool+`": {"releasedBefore": "`+
		cutoff.AddDate(0, 0, 1).Format(time.RFC3339)+`"}}`)

	tool, other, err := moved(t, ruledKind([]string{ver100, ver110, ver120}))
	require.NoError(t, err)
	assert.Equal(t, ver120, tool)
	assert.Equal(t, ver110, other)
}

// A rule that cannot be followed fails the run, which then moves nothing.
func TestUpdateRules_Refused(t *testing.T) {
	ranged := `": {"allowedVersions": "< 1.2.0"}`
	explicit := yaml.MustParse("apiVersion: " + kindAPIVersion + "\nkind: Transformer\n" +
		"metadata:\n  name: " + ruledTool + "?next\n")

	for name, c := range map[string]struct{ rules, want string }{
		"not JSON":        {"{", UpdateRulesEnv},
		"two objects":     {"{} {}", "one JSON object"},
		"an unknown word": {`{"a": {"allowed": "*"}}`, "allowed"},
		"null":            {`{"` + ruledTool + `": null}`, "has no rule"},
		"held in a range": {
			`{"` + ruledTool + `": {"held": true, "allowedVersions": "*"}}`, "moves to none",
		},
		"a bad range": {
			`{"` + ruledTool + `": {"allowedVersions": "newest"}}`, "the update rule for",
		},
		"a bad cutoff": {`{"` + ruledTool + `": {"releasedBefore": "monday"}}`, "monday"},
		"another setter in the text": {
			`{"` + ruledTool + `} ${` + ruledOther + ranged + `}`, "not one setter",
		},
		"a range of pre-releases": {
			`{"` + ruledTool + `": {"allowedVersions": "< 2.0.0", "preReleases": true}}`, "takes both",
		},
		"two for one source": {
			`{"` + ruledTool + ranged + `, "` + ruledTool + `?semver/minor": {}}`, "differ",
		},
		"an explicit Transformer's": {
			`{"` + ruledTool + "?next" + ranged + `}`, "states its policy",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(UpdateRulesEnv, c.rules)

			tool, other, err := moved(t, ruledKind([]string{ver100, ver110}), explicit.Copy())
			require.ErrorContains(t, err, c.want)
			assert.Equal(t, ver100, tool)
			assert.Equal(t, ver100, other)
		})
	}
}

// A source whose versions follow an order of their own refuses a range, and takes a
// cutoff; an engine that follows no rule refuses any.
func TestUpdateRules_Follower(t *testing.T) {
	e := floorEngine([]string{ver100}, released)
	e.OwnOrder = true

	require.NoError(t, e.Follow(&UpdateRule{AllowedVersions: anyVersion}))
	require.ErrorContains(t, e.Follow(&UpdateRule{AllowedVersions: "< 2.0.0"}), "order of their own")

	rules := ruled{ruledTool: {}}
	require.NoError(t, rules.hold(&recordingEngine{}, ruledOther))
	require.ErrorContains(t, rules.hold(&recordingEngine{}, ruledTool), "follows no update rule")
}
