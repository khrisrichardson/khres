// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package transform resolves the version a Git transformer pins, and caps the
// versions of a transformer with a gitRef at the Git tag it names.
package transform

import (
	"context"
	"errors"
	"fmt"

	"github.com/Masterminds/semver/v3"
	"k8s.io/klog/v2"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/auth"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform"
)

// Exists reports whether the Git remote at url is reachable, using the same
// authentication as the rest of the package.
func Exists(ctx context.Context, url string) bool {
	l := &provider.RemoteLister{
		Auth: auth.ResolveGitAuth(ctx, url),
	}

	return l.Exists(ctx, url)
}

// ResolveVersion fetches the remote refs and runs the selection policy for gt without changing
// any KRM resources. It returns the resolved and latest versions, each as its SemVer string
// when it parsed as one and as its name otherwise, and fails when nothing matches.
func ResolveVersion(
	ctx context.Context, gt *v1alpha1.Transformer,
) (resolved, latest string, err error) {
	engine := transform.NewGitEngine(gt, krm.NewIndex(nil))
	if collectErr := engine.CollectData(ctx); collectErr != nil {
		return "", "", collectErr
	}
	if resolveErr := engine.Base.Resolve(engine.FilterRe); resolveErr != nil {
		return "", "", resolveErr
	}
	resolved, latest = engine.Versions()
	return resolved, latest, nil
}

// ErrNoGitRef is what Ceiling returns for an empty ref, which sets no cap.
var ErrNoGitRef = errors.New("no gitRef, so no ceiling")

// Ceiling returns the version that caps a resource's GitRef: the version resolved by the Git
// Transformer named ref in idx or, when idx has none, by a virtual Transformer for ref as a
// repository URL. It returns ErrNoGitRef for an empty ref, which sets no cap. A ref it cannot
// resolve to a SemVer version fails, since dropping the cap would let the pin move past it.
func Ceiling(ctx context.Context, idx *krm.Index, ref string) (*semver.Version, error) {
	if ref == "" {
		return nil, ErrNoGitRef
	}
	gt, ok, err := transformerNamed(idx, ref)
	switch {
	case err != nil:
		return nil, fmt.Errorf("gitRef %s: invalid Git Transformer: %w", ref, err)
	case !ok && !Exists(ctx, ref):
		return nil, fmt.Errorf("gitRef %s names no Git Transformer and no reachable repository", ref)
	case !ok:
		gt = v1alpha1.NewVirtualTransformer(ref)
	}
	resolved, _, err := ResolveVersion(ctx, gt)
	if err != nil {
		return nil, fmt.Errorf("gitRef %s: %w", ref, err)
	}
	cv, err := semver.NewVersion(resolved)
	if err != nil {
		return nil, fmt.Errorf(
			"gitRef %s resolves to %s, which is not a SemVer version to cap at", ref, resolved)
	}
	klog.V(2).InfoS("git ceiling active", "gitRef", ref, "ceiling", cv.String())
	return cv, nil
}

// Cap returns the ktransform.ListEngine Cap of a resource whose gitRef is ref: it keeps the
// candidates no newer than the version ref's Git Transformer resolves, whatever their major
// version, and those whose names, as name reads them, are not SemVer versions; with an empty
// ref, all of them.
func Cap[M any](
	idx *krm.Index, ref string, name func(M) string,
) func(ctx context.Context, candidates []M) ([]M, error) {
	return func(ctx context.Context, candidates []M) ([]M, error) {
		ceiling, err := Ceiling(ctx, idx, ref)
		if errors.Is(err, ErrNoGitRef) {
			return candidates, nil
		}
		if err != nil {
			return nil, err
		}
		return ktransform.BelowCeiling(candidates, ceiling, name), nil
	}
}

// transformerNamed returns the Git Transformer named name in idx, which may be nil, and
// whether there is one.
func transformerNamed(idx *krm.Index, name string) (*v1alpha1.Transformer, bool, error) {
	if idx == nil {
		return nil, false, nil
	}
	node, ok := idx.Get(v1alpha1.Group+"/"+v1alpha1.Version, v1alpha1.KindTransformer, name)
	if !ok {
		return nil, false, nil
	}
	gt := &v1alpha1.Transformer{}
	if err := yaml.Unmarshal([]byte(node.MustString()), gt); err != nil {
		return nil, true, err
	}
	return gt, true, nil
}
