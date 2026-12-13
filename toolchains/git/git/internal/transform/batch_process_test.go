// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/khrisrichardson/khres/toolchains/git/git/internal/gittest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/git/git/internal/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
)

func explicitTransformer(name, url, extraSpec string) string {
	return fmt.Sprintf(`apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: %s
  annotations:
    config.kubernetes.io/path: transformer.yaml
spec:
  gitRepository:
    url: %s
  paths:
  - data.version
  targets:
  - name: app
%s`, name, url, extraSpec)
}

func appConfigMap(extraData string) string {
	return `apiVersion: v1
kind: ConfigMap
metadata:
  name: app
  annotations:
    config.kubernetes.io/path: cm.yaml
data:
  version: unset
` + extraData
}

func resourceList(t *testing.T, docs ...string) *framework.ResourceList {
	t.Helper()

	items := make([]*yaml.RNode, 0, len(docs))
	for _, d := range docs {
		node, err := yaml.Parse(d)
		require.NoError(t, err)

		items = append(items, node)
	}

	return &framework.ResourceList{Items: items}
}

func TestKind_ExplicitTransformer_LocalRepo(t *testing.T) {
	r := gittest.New(t)
	c1 := r.Commit("one")
	c2 := r.Commit("two")
	r.AnnotatedTag("v1.0.0", c1)
	tagObject := r.AnnotatedTag("v1.2.0", c2)
	r.LightweightTag("not-a-version", c2)

	rl := resourceList(t,
		explicitTransformer("local", r.URL(), ""),
		appConfigMap("  sha: old # kpt-set: ${local?ref/hash/string}\n"),
		// Not selected by the transformer's targets, so left alone.
		`apiVersion: v1
kind: ConfigMap
metadata:
  name: other
data:
  version: unset
`,
	)

	k := transform.NewKind(transform.WithHosts([]string{invalidHost}))
	require.NoError(t, k.Process(context.Background(), rl))

	app := rl.Items[1].GetDataMap()
	assert.Equal(t, "v1.2.0", app["version"], "path override")
	assert.Equal(t, c2.String(), app["sha"], "setter gets the commit, not tag %s", tagObject)
	assert.Equal(t, "unset", rl.Items[2].GetDataMap()["version"])

	require.Len(t, rl.Results, 1)
	assert.Equal(t, "["+r.URL()+"] updated to v1.2.0", rl.Results[0].Message)
	assert.Equal(t, framework.Info, rl.Results[0].Severity)
	assert.Equal(t, "cm.yaml", rl.Results[0].File.Path)
}

// A build pin names the tag and the commit it checks out in one value, as an
// image pin names its tag and digest: the comment holds both setters.
func TestKind_TagAtCommit(t *testing.T) {
	r := gittest.New(t)
	commit := r.Commit("one")
	r.AnnotatedTag("v1.2.0", commit)

	rl := resourceList(t,
		explicitTransformer("local", r.URL(), ""),
		appConfigMap("  pin: old # kpt-set: ${local}@sha1:${local?ref/hash/string}\n"),
	)

	k := transform.NewKind(transform.WithHosts([]string{invalidHost}))
	require.NoError(t, k.Process(context.Background(), rl))

	assert.Equal(t, "v1.2.0@sha1:"+commit.String(), rl.Items[1].GetDataMap()["pin"])
}

func TestKind_ConstraintWarnsAboutNewerVersion(t *testing.T) {
	r := gittest.New(t)
	c1 := r.Commit("one")
	c2 := r.Commit("two")
	r.LightweightTag("v1.0.0", c1)
	r.LightweightTag("v2.0.0", c2)

	rl := resourceList(t,
		explicitTransformer("local", r.URL(), "  policy:\n    semver:\n      constraints: \"<2\"\n"),
		appConfigMap("  sha: old # kpt-set: ${local?ref/hash/short}\n"),
	)

	k := transform.NewKind(transform.WithHosts(nil))
	require.NoError(t, k.Process(context.Background(), rl))

	app := rl.Items[1].GetDataMap()
	assert.Equal(t, "v1.0.0", app["version"])
	assert.Equal(t, c1.String()[:7], app["sha"])
	require.Len(t, rl.Results, 1)
	assert.Equal(t, framework.Warning, rl.Results[0].Severity)
	assert.Contains(t, rl.Results[0].Message, "(latest available: v2.0.0)")
}

func TestKind_NothingToDo(t *testing.T) {
	rl := resourceList(t,
		appConfigMap("  plain: value # an ordinary comment\n"),
		// Wrong group: not a Git transformer, so it is never fetched.
		`apiVersion: other.example/v1alpha1
kind: Transformer
metadata:
  name: foreign
spec:
  gitRepository:
    url: https://example.invalid/org/repo.git
`,
	)
	before := rl.Items[0].MustString()

	k := transform.NewKind(transform.WithHosts([]string{invalidHost}))
	require.NoError(t, k.Process(context.Background(), rl))

	assert.Equal(t, before, rl.Items[0].MustString())
	assert.Empty(t, rl.Results)
}

func TestKind_InvalidTransformerIsSkipped(t *testing.T) {
	// spec is a string, so the Transformer is invalid; it gets an error result and the run
	// carries on.
	rl := resourceList(t, `apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: broken
spec: not-a-map
`, appConfigMap(""))

	k := transform.NewKind(transform.WithHosts(nil))
	require.NoError(t, k.Process(context.Background(), rl))

	assert.Equal(t, "unset", rl.Items[1].GetDataMap()["version"])
	require.Len(t, rl.Results, 1)
	assert.Equal(t, framework.Error, rl.Results[0].Severity)
	assert.Contains(t, rl.Results[0].Message, `invalid Transformer "broken"`)
}

func TestKind_FetchErrorIsReturned(t *testing.T) {
	gittest.Hermetic(t)
	missing := "file://" + t.TempDir() + "/absent"
	rl := resourceList(t, explicitTransformer("missing", missing, ""), appConfigMap(""))

	// Bound the default lister's retries with the context.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	k := transform.NewKind(transform.WithHosts(nil))
	err := k.Process(ctx, rl)

	require.ErrorContains(t, err, "git fetch failed for "+missing)
	assert.Equal(t, "unset", rl.Items[1].GetDataMap()["version"])
}

// TestKind_DiscoveredSetterReusesNamedTransformer checks that a setter whose URL is
// the name of an explicit transformer is served by that transformer, so no virtual engine
// fetches the discovered URL.
func TestKind_DiscoveredSetterReusesNamedTransformer(t *testing.T) {
	const name = "https://example.invalid/org/repo.git"

	r := gittest.New(t)
	r.LightweightTag("v3.0.0", r.Commit("one"))

	rl := resourceList(t,
		explicitTransformer(name, r.URL(), ""),
		appConfigMap("  image: repo:v0 # kpt-set: ${"+name+"}\n"),
	)

	// A fetch of example.invalid fails; bound it so a regression fails fast.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	k := transform.NewKind(transform.WithHosts([]string{invalidHost}))
	require.NoError(t, k.Process(ctx, rl))
	assert.Equal(t, "v3.0.0", rl.Items[1].GetDataMap()["version"])
	assert.Equal(t, "v3.0.0", rl.Items[1].GetDataMap()["image"], "the setter is written too")
}

// TestKind_SetterNamedAfterTransformer checks the documented ${<metadata.name>}
// setter form, which setter discovery cannot find because it names no URL.
func TestKind_SetterNamedAfterTransformer(t *testing.T) {
	r := gittest.New(t)
	r.LightweightTag("v2.1.0", r.Commit("one"))

	rl := resourceList(t,
		explicitTransformer("my-app", r.URL(), ""),
		appConfigMap("  image: dev.local/app:0.0.0 # kpt-set: dev.local/app:${my-app}\n"+
			"  major: \"0\" # kpt-set: ${my-app?semver/major}\n"),
	)

	require.NoError(t, transform.NewKind(transform.WithHosts(nil)).Process(context.Background(), rl))
	data := rl.Items[1].GetDataMap()
	assert.Equal(t, "dev.local/app:v2.1.0", data["image"])
	assert.Equal(t, "2", data["major"])
	assert.Equal(t, "v2.1.0", data["version"])
}

// TestKind_AsKRMFunction runs the transformer as kustomize and kpt run it: the
// Transformer arrives as the functionConfig, not as an item, and is not written back.
func TestKind_AsKRMFunction(t *testing.T) {
	r := gittest.New(t)
	r.LightweightTag("v1.4.0", r.Commit("one"))

	indent := func(doc string) string {
		return "  " + strings.ReplaceAll(strings.TrimSuffix(doc, "\n"), "\n", "\n  ") + "\n"
	}
	in := "apiVersion: config.kubernetes.io/v1\nkind: ResourceList\nfunctionConfig:\n" +
		indent(explicitTransformer("my-app", r.URL(), "")) +
		"items:\n-" + strings.TrimPrefix(indent(appConfigMap(
		"  image: app:v0 # kpt-set: app:${my-app}\n")), " ")

	var out bytes.Buffer
	require.NoError(t, krm.ExecuteFunction(context.Background(), strings.NewReader(in), &out,
		transform.NewKind(transform.WithHosts(nil))))

	rl, err := yaml.Parse(out.String())
	require.NoError(t, err)
	items, err := rl.Pipe(yaml.Lookup("items"))
	require.NoError(t, err)
	elems, err := items.Elements()
	require.NoError(t, err)
	require.Len(t, elems, 1, "only the ConfigMap is written back")
	data := elems[0].GetDataMap()
	assert.Equal(t, "v1.4.0", data["version"], "set through spec.paths")
	assert.Equal(t, "app:v1.4.0", data["image"], "set through the setter")
}
