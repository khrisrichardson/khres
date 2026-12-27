// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
)

// kept is how much of a failed command's output Dagger keeps, its end.
const kept = 100 << 10

// failedRun returns what a run writes that reports n results, changes its item and
// then fails with cause, and checks that the package stays as it was.
func failedRun(t *testing.T, n int, cause error) string {
	t.Helper()

	pkg := writePackage(t, map[string]string{fileCM: manifestCM})
	proc := funcProcessor(func(_ context.Context, rl *framework.ResourceList) error {
		require.NoError(t, rl.Items[0].SetMapField(nil, "metadata"))

		for i := range n {
			rl.Results = append(rl.Results, &framework.Result{
				Message: fmt.Sprintf("result %d", i), Severity: framework.Info,
				Tags: map[string]string{"reason": "current"},
			})
		}

		return cause
	})

	var out bytes.Buffer

	require.ErrorIs(t, ExecuteStandardPipeline(context.Background(),
		StandardRunnerConfig{PackagePath: pkg, Failed: &out}, proc), cause)
	assert.Equal(t, manifestCM, readFile(t, filepath.Join(pkg, fileCM)), "package untouched")

	return out.String()
}

// A run that fails writes what it reported, and why it failed last, as a KRM
// ResourceList that holds no item, so none of its changes can be taken from it.
func TestFailedResults(t *testing.T) {
	out := failedRun(t, 2, errors.New("boom: \"quoted\"\nsecond line"))
	assert.Contains(t, out, "apiVersion: config.kubernetes.io/v1\nkind: ResourceList\nitems: []\n")

	got, err := FailedResults(out)
	require.NoError(t, err)
	require.Len(t, got, 3)
	assert.Equal(t, "result 0", got[0].Message)
	assert.Equal(t, map[string]string{"reason": "current"}, got[1].Tags)
	assert.Equal(t, &framework.Result{
		Message: "boom: \"quoted\"\nsecond line", Severity: framework.Error,
	}, got[2])
}

// Output that is not a whole ResourceList with results is refused, never read as a
// run that found nothing: none at all, a list that lost its start at any byte, as
// one past what Dagger keeps does, or one that lost its end.
func TestFailedResults_NotWhole(t *testing.T) {
	for name, out := range map[string]string{
		"empty":        "",
		"not YAML":     "panic: {",
		"other kind":   "apiVersion: v1\nkind: List\nresults:\n- message: a\n",
		"no results":   "apiVersion: config.kubernetes.io/v1\nkind: ResourceList\nitems: []\n",
		"results only": "results:\n- message: a\n",
	} {
		_, err := FailedResults(out)
		require.Error(t, err, name)
	}

	small := failedRun(t, 3, errors.New("boom"))
	for i := 1; i < len(small); i++ {
		_, err := FailedResults(small[i:])
		require.Error(t, err, "without its first %d bytes", i)
	}

	large := failedRun(t, 2000, errors.New("boom"))
	require.Greater(t, len(large), kept)

	_, err := FailedResults(large[len(large)-kept:])
	require.Error(t, err)

	got, err := FailedResults(large)
	require.NoError(t, err)
	assert.Len(t, got, 2001)
}

// What may authorize a request is taken out of a URL, wherever an error quotes it,
// and a setter or an image reference stays as it is.
func TestRedact(t *testing.T) {
	const (
		setter = "${https://example.invalid/a.git?semver/minor}"
		image  = "https://example.invalid/a:v1@sha256:aa"
	)

	for _, c := range []struct{ text, want string }{
		{`Get "https://user:planted@example.invalid/a?b": EOF`, `Get "https://example.invalid/a?b": EOF`},
		{"https://planted@example.invalid/a.git: 401", "https://example.invalid/a.git: 401"},
		{"ssh://git:planted@example.invalid/a.git", "ssh://example.invalid/a.git"},
		{
			`Get "https://example.invalid/f?s=planted&t=planted": EOF`,
			`Get "https://example.invalid/f?s=redacted&t=redacted": EOF`,
		},
		{setter, setter},
		{image, image},
	} {
		assert.Equal(t, c.want, Redact(c.text))
	}

	assert.NotContains(t, failedRun(t, 0,
		errors.New(`Get "https://user:planted@example.invalid/?t=planted": EOF`)), "planted")
}
