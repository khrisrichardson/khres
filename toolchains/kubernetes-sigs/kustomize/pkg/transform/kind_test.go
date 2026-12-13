// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
)

// The fixtures of the Kind tests: the Transformers' API version and host, and
// the files their setters are in.
const (
	kindAPIVersion = "example.invalid/v1"
	kindHost       = "example.invalid"
	envYAML        = "env.yaml"
	clusterYAML    = "cluster.yaml"
)

// recordingEngine is an Engine that records the files it is targeted at.
type recordingEngine struct {
	targets []string
}

func (*recordingEngine) Default() error                    { return nil }
func (*recordingEngine) CollectData(context.Context) error { return nil }
func (*recordingEngine) Apply([]*yaml.RNode) error         { return nil }
func (*recordingEngine) Results() []*framework.Result      { return nil }
func (e *recordingEngine) Target(path string)              { e.targets = append(e.targets, path) }

// A setter binds to the Transformer it names: a setter naming an explicit
// Transformer, alone or with a suffix, is its, wherever it is, and one naming the
// Transformer's source has an engine of its own, with the source's defaults. So a
// Transformer with a policy of its own, such as one that admits betas, never
// governs the pins that name its source.
func TestKind_BindsSettersByName(t *testing.T) {
	const source = "https://example.invalid/org/repo.git"

	items := []*yaml.RNode{
		yaml.MustParse(`apiVersion: example.invalid/v1
kind: Transformer
metadata:
  name: next
  annotations:
    config.kubernetes.io/path: next.yaml
spec:
  url: ` + source + `
`),
		yaml.MustParse(`apiVersion: v1
kind: ConfigMap
metadata:
  name: env
  annotations:
    config.kubernetes.io/path: env.yaml
data:
  next: v0 # kpt-set: ${next}
  minor: "0" # kpt-set: ${next?semver/minor}
`),
		yaml.MustParse(`apiVersion: v1
kind: ConfigMap
metadata:
  name: cluster
  annotations:
    config.kubernetes.io/path: cluster.yaml
data:
  version: v0 # kpt-set: ${` + source + `}
  nextish: v0 # kpt-set: ${nextgen}
`),
	}
	explicit := &recordingEngine{}

	var discovered []*recordingEngine

	k := &Kind{
		APIVersion: kindAPIVersion,
		Hosts:      []string{kindHost},
		Signature:  regexp.MustCompile(`\$\{(https://[^}?]+\.git)[^}]*\}`),
		Explicit: func(*framework.ResourceList, *yaml.RNode, *krm.Index) (Engine, bool) {
			return explicit, true
		},
		Discovered: func(setterURL string, _ *krm.Index) (Engine, string, error) {
			e := &recordingEngine{}
			discovered = append(discovered, e)

			return e, setterURL, nil
		},
	}

	require.NoError(t, k.Process(context.Background(), &framework.ResourceList{Items: items}))

	assert.Equal(t, []string{envYAML}, explicit.targets,
		"the Transformer writes the setters that name it, and no other")
	require.Len(t, discovered, 1)
	assert.Equal(t, []string{clusterYAML}, discovered[0].targets,
		"the setter naming the source has the source's own engine")
}

// A setter binds to the longest Transformer name it starts with, so a second
// policy for one source, named by the source's URL with a qualifier, owns the
// setters that name it with that qualifier, and neither the Transformer named by
// the bare URL nor source discovery reads the qualifier as a selector.
func TestKind_BindsSettersToTheLongestName(t *testing.T) {
	const source = "https://example.invalid/org/repo.git"

	transformer := func(name string) *yaml.RNode {
		return yaml.MustParse(`apiVersion: example.invalid/v1
kind: Transformer
metadata:
  name: ` + name + `
  annotations:
    config.kubernetes.io/path: transformers.yaml
`)
	}
	env := yaml.MustParse(`apiVersion: v1
kind: ConfigMap
metadata:
  name: env
  annotations:
    config.kubernetes.io/path: env.yaml
data:
  next: v0 # kpt-set: ${` + source + `?next}
  minor: "0" # kpt-set: ${` + source + `?next?semver/minor}
`)
	cluster := yaml.MustParse(`apiVersion: v1
kind: ConfigMap
metadata:
  name: cluster
  annotations:
    config.kubernetes.io/path: cluster.yaml
data:
  version: v0 # kpt-set: ${` + source + `}
`)
	signature := regexp.MustCompile(`\$\{(https://[^}?]+\.git)[^}]*\}`)

	t.Run("beside the Transformer of the bare URL", func(t *testing.T) {
		engines := map[string]*recordingEngine{}
		k := &Kind{
			APIVersion: kindAPIVersion,
			Hosts:      []string{kindHost},
			Signature:  signature,
			Explicit: func(_ *framework.ResourceList, item *yaml.RNode, _ *krm.Index) (Engine, bool) {
				e := &recordingEngine{}
				engines[item.GetName()] = e

				return e, true
			},
			Discovered: func(string, *krm.Index) (Engine, string, error) {
				t.Fatal("a setter naming an explicit Transformer is discovered")

				return nil, "", nil
			},
		}
		items := []*yaml.RNode{transformer(source), transformer(source + "?next"), env, cluster}
		require.NoError(t, k.Process(context.Background(), &framework.ResourceList{Items: items}))
		assert.Equal(t, []string{envYAML}, engines[source+"?next"].targets)
		assert.Equal(t, []string{clusterYAML}, engines[source].targets)
	})

	t.Run("beside discovery of the bare URL", func(t *testing.T) {
		explicit := &recordingEngine{}
		discovered := map[string]*recordingEngine{}
		k := &Kind{
			APIVersion: kindAPIVersion,
			Hosts:      []string{kindHost},
			Signature:  signature,
			Explicit: func(*framework.ResourceList, *yaml.RNode, *krm.Index) (Engine, bool) {
				return explicit, true
			},
			Discovered: func(setterURL string, _ *krm.Index) (Engine, string, error) {
				e := &recordingEngine{}
				discovered[setterURL] = e

				return e, setterURL, nil
			},
		}
		items := []*yaml.RNode{transformer(source + "?next"), env, cluster}
		require.NoError(t, k.Process(context.Background(), &framework.ResourceList{Items: items}))
		assert.Equal(t, []string{envYAML}, explicit.targets)
		require.Len(t, discovered, 1)
		assert.Equal(t, []string{clusterYAML}, discovered[source].targets,
			"only the setter of the bare URL is discovered")
	})
}

// A kind claims every setter on its hosts: one in the form it reads, and one in
// any other form Setter matches, for CheckSetters to reject. It claims none on
// another host, and none in a form neither reads.
func TestKind_Claims(t *testing.T) {
	host := regexp.QuoteMeta(kindHost)

	k := &Kind{
		Hosts:     []string{kindHost},
		Signature: regexp.MustCompile(`\$\{(https://[^}?]+\.git)(?:\?[^}]+)?\}`),
		Setter:    regexp.MustCompile(`\$\{` + host + `/[^}]+\}`),
	}
	for setter, want := range map[string]bool{
		"https://" + kindHost + "/org/repo.git":                 true,
		"https://" + kindHost + "/org/repo.git?ref/hash/string": true,
		kindHost + "/org/repo.git":                              true,
		"https://other.invalid/org/repo.git":                    false,
		"dagger.toml":                                           false,
	} {
		if got := k.Claims(setter); got != want {
			t.Errorf("Claims(%q) = %v, want %v", setter, got, want)
		}
	}

	if (&Kind{}).Claims("https://" + kindHost + "/org/repo.git") {
		t.Error("a kind with no patterns claims a setter")
	}
}
