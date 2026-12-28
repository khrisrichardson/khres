// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// metaRef is a protocol carrier that contributes extra setters.
type metaRef struct {
	name string
	meta map[string]string
}

func (m metaRef) GetMetadata() map[string]string { return m.meta }

const allSettersManifest = `apiVersion: v1
kind: ConfigMap
metadata:
  name: cm
data:
  full: x # kpt-set: ${r}
  major: x # kpt-set: ${r?semver/major}
  majorMinor: x # kpt-set: ${r?semver/major.minor}
  mmp: x # kpt-set: ${r?semver/major.minor.patch}
  minor: x # kpt-set: ${r?semver/minor}
  patch: x # kpt-set: ${r?semver/patch}
  pre: x # kpt-set: ${r?semver/prerelease}
  build: x # kpt-set: ${r?semver/metadata}
  original: x # kpt-set: ${r?semver/original}
  str: x # kpt-set: ${r?semver/string}
  untouched: keep # kpt-set: ${other}
`

func dataField(t *testing.T, node *yaml.RNode, key string) string {
	t.Helper()

	f, err := node.Pipe(yaml.Lookup("data", key))
	require.NoError(t, err)
	require.NotNil(t, f, "field %s", key)

	return yaml.GetValue(f)
}

func TestApplySetters_SemVerParts(t *testing.T) {
	node := yaml.MustParse(allSettersManifest)
	e := &BaseEngine[string]{
		Name:   "r",
		Status: &version.Status[string]{Resolved: sv(t, "v1.22.3-rc.1+build.7")},
	}

	changed, err := e.ApplySetters([]*yaml.RNode{node}, nil)
	require.NoError(t, err)
	require.Len(t, changed, 1)

	want := map[string]string{
		"full":       "v1.22.3-rc.1+build.7",
		"major":      "1",
		"majorMinor": "1.22",
		"mmp":        "1.22.3",
		"minor":      "22",
		"patch":      "3",
		"pre":        "rc.1",
		"build":      "build.7",
		"original":   "v1.22.3-rc.1+build.7",
		"str":        "1.22.3-rc.1+build.7",
		"untouched":  "keep",
	}
	for k, v := range want {
		assert.Equal(t, v, dataField(t, node, k), "field %s", k)
	}
}

// A value moves with its setter whichever side of it another comment stands,
// and the line's comments stay as written.
func TestApplySetters_BesideOtherComments(t *testing.T) {
	for _, comment := range []string{
		"# kpt-set: ${r}",
		"# pin: pkg:npm/r # kpt-set: ${r}",
		"# kpt-set: ${r} # pin: pkg:npm/r",
	} {
		node := yaml.MustParse("data:\n  a: v1.0.0 " + comment + "\n")
		e := &BaseEngine[string]{
			Name:   "r",
			Status: &version.Status[string]{Resolved: sv(t, "v1.2.0")},
		}

		changed, err := e.ApplySetters([]*yaml.RNode{node}, nil)
		require.NoError(t, err)
		assert.Len(t, changed, 1, comment)
		assert.Equal(t, "data:\n  a: v1.2.0 "+comment+"\n", node.MustString())
	}
}

// The comments of a line come back as they were whatever the value becomes, and
// also when the setters cannot be applied, on every line of the node.
func TestApplySetters_RestoresComments(t *testing.T) {
	const (
		first = "# why  it is #1 # pin: pkg:npm/r # kpt-set: ${r}"
		last  = "# kpt-set: ${r}-${other}\t# pin: pkg:npm/r #end"
	)

	for name, tt := range map[string]struct {
		winner, second, want string
		fails                bool
	}{
		"a longer value": {
			winner: "v1.2.0-rc.1+a.long.build", second: "v1-b", want: "v1.2.0-rc.1+a.long.build",
		},
		"a value that takes quotes": {winner: "v1 #2", second: "v1-b", want: "'v1 #2'"},
		"a line apply-setters fails on": {
			winner: "v2", second: "no match", want: "v2", fails: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			node := yaml.MustParse("a: v1 " + first + "\nb: " + tt.second + " " + last + "\n")
			e := &BaseEngine[string]{
				Name:    "r",
				Status:  &version.Status[string]{Resolved: sv(t, "v1.2.0")},
				ValueFn: func(string) string { return tt.winner },
			}

			_, err := e.ApplySetters([]*yaml.RNode{node}, nil)
			assert.Equal(t, tt.fails, err != nil, "%v", err)

			lines := strings.Split(node.MustString(), "\n")
			assert.Equal(t, "a: "+tt.want+" "+first, lines[0])
			assert.True(t, strings.HasSuffix(lines[1], " "+last), lines[1])
		})
	}
}

func TestApplySetters_NoSemVerOnlyFullValue(t *testing.T) {
	node := yaml.MustParse(allSettersManifest)
	e := &BaseEngine[string]{
		Name:   "r",
		Status: &version.Status[string]{Resolved: &version.Version[string]{Value: "main"}},
	}

	changed, err := e.ApplySetters([]*yaml.RNode{node}, nil)
	require.NoError(t, err)
	require.Len(t, changed, 1)

	assert.Equal(t, "main", dataField(t, node, "full"))
	assert.Equal(t, "x", dataField(t, node, "major"), "semver setters need a parsed version")
}

func TestApplySetters_ValueFnOverridesPrimaryValue(t *testing.T) {
	node := yaml.MustParse(allSettersManifest)
	res := sv(t, "1.2.3")
	res.Data = "1.2.3@sha256:abc"
	e := &BaseEngine[string]{
		Name:    "r",
		ValueFn: func(d string) string { return d },
		Status:  &version.Status[string]{Resolved: res},
	}

	_, err := e.ApplySetters([]*yaml.RNode{node}, nil)
	require.NoError(t, err)

	assert.Equal(t, "1.2.3@sha256:abc", dataField(t, node, "full"))
	assert.Equal(t, "1.2", dataField(t, node, "majorMinor"), "semver parts use SemVer")
}

func TestApplySetters_MetadataProvider(t *testing.T) {
	manifest := `apiVersion: v1
kind: ConfigMap
metadata:
  name: cm
data:
  ref: x # kpt-set: ${repo}
  sha: x # kpt-set: ${repo?ref/hash/short}
  digest: x # kpt-set: ${repo@digest}
`
	node := yaml.MustParse(manifest)
	e := &BaseEngine[metaRef]{
		Name: "repo",
		Status: &version.Status[metaRef]{Resolved: &version.Version[metaRef]{
			Value: refV1,
			Data: metaRef{name: refV1, meta: map[string]string{
				"?ref/hash/short": "a1b2c3d",
				"@digest":         "sha256:feed",
			}},
		}},
	}

	changed, err := e.ApplySetters([]*yaml.RNode{node}, nil)
	require.NoError(t, err)
	require.Len(t, changed, 1)

	assert.Equal(t, refV1, dataField(t, node, "ref"))
	assert.Equal(t, "a1b2c3d", dataField(t, node, "sha"))
	assert.Equal(t, "sha256:feed", dataField(t, node, "digest"))
}

func TestApplySetters_ReportsOnlyChangedNodes(t *testing.T) {
	stale := yaml.MustParse(
		"apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\ndata:\n" +
			"  v: old # kpt-set: ${r}\n")
	current := yaml.MustParse(
		"apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: b\ndata:\n" +
			"  v: new # kpt-set: ${r}\n")
	unrelated := yaml.MustParse(
		"apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\ndata:\n  v: old\n")

	e := &BaseEngine[string]{
		Name:   "r",
		Status: &version.Status[string]{Resolved: &version.Version[string]{Value: valueNew}},
	}

	changed, err := e.ApplySetters([]*yaml.RNode{stale, current, unrelated}, nil)
	require.NoError(t, err)
	require.Len(t, changed, 1)
	assert.Equal(t, "a", changed[0].GetName())

	again, err := e.ApplySetters([]*yaml.RNode{stale, current, unrelated}, nil)
	require.NoError(t, err)
	assert.Empty(t, again, "a second pass is a no-op")
}

func TestApplySetters_Unresolved(t *testing.T) {
	node := yaml.MustParse(allSettersManifest)
	before := node.MustString()

	for _, e := range []*BaseEngine[string]{
		{Name: "r"},
		{Name: "r", Status: &version.Status[string]{}},
	} {
		changed, err := e.ApplySetters([]*yaml.RNode{node}, nil)
		require.NoError(t, err)
		assert.Nil(t, changed)
	}

	assert.Equal(t, before, node.MustString())
}

// An engine writes the setters named by its Setters, and only those: one built from
// an explicit Transformer writes the resource's name, not its source's, which a
// setter names when it wants the source's defaults.
func TestApplySetters_Setters(t *testing.T) {
	manifest := `apiVersion: v1
kind: ConfigMap
metadata:
  name: app
data:
  byURL: old # kpt-set: ${https://github.com/org/repo.git}
  byName: old # kpt-set: ${my-app}
  minor: old # kpt-set: ${my-app?semver/minor}
`
	sv := semver.MustParse("v1.4.2")
	resolved := &version.Status[string]{
		Resolved: &version.Version[string]{Value: "v1.4.2", SemVer: sv},
	}

	explicit := &BaseEngine[string]{
		Name: "https://github.com/org/repo.git", Setters: []string{"my-app"}, Status: resolved,
	}
	node := yaml.MustParse(manifest)
	_, err := explicit.ApplySetters([]*yaml.RNode{node}, nil)
	require.NoError(t, err)

	data := node.GetDataMap()
	assert.Equal(t, "old", data["byURL"], "a setter naming the source is not the Transformer's")
	assert.Equal(t, "v1.4.2", data["byName"])
	assert.Equal(t, "4", data["minor"])

	discovered := &BaseEngine[string]{Name: "https://github.com/org/repo.git", Status: resolved}
	node = yaml.MustParse(manifest)
	_, err = discovered.ApplySetters([]*yaml.RNode{node}, nil)
	require.NoError(t, err)

	data = node.GetDataMap()
	assert.Equal(t, "v1.4.2", data["byURL"], "with no Setters, the engine writes its Name's")
	assert.Equal(t, "old", data["byName"])
}

func TestStableOrNewest(t *testing.T) {
	id := func(s string) string { return s }
	winner, newest, ok := StableOrNewest([]string{ver120, "1.3.0-rc.1", "x", "1.1.0"}, id, nil)
	assert.True(t, ok)
	assert.Equal(t, ver120, winner, "the highest stable")
	assert.Equal(t, "1.3.0-rc.1", newest)

	winner, _, ok = StableOrNewest([]string{"1.0.0-rc.1", "1.0.0-rc.2"}, id, nil)
	assert.True(t, ok)
	assert.Equal(t, "1.0.0-rc.2", winner, "with none stable, the newest")

	notVer120 := func(s string) bool { return s != ver120 }
	winner, _, _ = StableOrNewest([]string{ver120, "1.1.0"}, id, notVer120)
	assert.Equal(t, "1.1.0", winner, "stable also accepts it")

	_, _, ok = StableOrNewest([]string{"x"}, id, nil)
	assert.False(t, ok, "nothing SemVer")
}
