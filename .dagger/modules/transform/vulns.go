// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/google/osv.dev/pkg/osv"
	khcore "github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/core"

	"dagger/transform/internal/dagger"
	gotool "dagger/transform/internal/dagger/clients/golang"
)

// daggerSDK is the Dagger Go SDK's module, which moves only with the engine
// release dagger.toml names.
const daggerSDK = "dagger.io/dagger"

// proxy is the Go module proxy, which lists a module's tagged releases.
const proxy = "https://proxy.golang.org"

// proxyLimit bounds a module's list of releases.
const proxyLimit = 1 << 20

// vulnFix moves, in every Go module, each requirement that a known
// vulnerability affects to at least the smallest version that fixes it, whether
// the module's code reaches the vulnerability or not: osv.dev, which OpenSSF
// Scorecard counts, lists every requirement go.mod names. A fix osv.dev names
// as an untagged commit moves to the first tagged release at or above it, and
// waits for one. A requirement go.mod replaces, such as a workspace module or a
// library a port holds, and the Dagger SDK, are held, and do not move.
//
// Each fix is a floor, not a pin. One fix's release may require a newer
// version of another fixed requirement, as golang.org/x/net v0.64.0 requires
// golang.org/x/crypto v0.60.0 where v0.59.0 fixes x/crypto, so go get runs once
// per requirement, and only while go.mod still requires it below its fix. go
// get then only upgrades, and no fix moves another back down.
func vulnFix(ctx context.Context, source *dagger.Directory) (*dagger.Changeset, error) {
	mods, err := workspace.GoModules(ctx, source)
	if err != nil {
		return nil, err
	}

	requires, all, err := movableIn(ctx, source, mods)
	if err != nil {
		return nil, err
	}

	fixes, err := osv.Fixes(ctx, khcore.RetryClient, all)
	if err != nil {
		return nil, err
	}

	gets := map[string][]module.Version{}
	releases := map[osv.Package]string{}

	for _, m := range mods {
		for _, p := range requires[m.Path] {
			fix, ok := fixes[p]
			if !ok {
				continue
			}

			v, ok := releases[p]
			if !ok {
				if v, err = release(ctx, khcore.RetryClient, p.Name, fix); err != nil {
					return nil, err
				}

				releases[p] = v
			}

			if v != "" {
				gets[m.Path] = append(gets[m.Path], module.Version{Path: p.Name, Version: v})
			}
		}
	}

	return workspace.EachChange(ctx, source, mods,
		func(ctx context.Context, t workspace.GoModule) (*dagger.Changeset, error) {
			goIn := func(dir *dagger.Directory) *gotool.Golang {
				return gotool.New(gotool.GolangOpts{Source: dir}).WithWorkDir(t.Path)
			}
			file := path.Join(t.Path, "go.mod")

			fixed, moved := source, false
			for _, fix := range gets[t.Path] {
				contents, err := fixed.File(file).Contents(ctx)
				if err != nil {
					return nil, fmt.Errorf("read %s: %w", file, err)
				}

				below, err := requiresBelow(file, []byte(contents), fix)
				if err != nil {
					return nil, err
				}

				if below {
					fixed = goIn(fixed).Get().WithExec([]string{fix.String()}).Directory()
					moved = true
				}
			}

			if !moved {
				return source.Changes(source), nil
			}

			return goIn(fixed).Mod().Tidy().Directory().Changes(source), nil
		})
}

// requiresBelow reports whether file, a go.mod with contents, requires fix's
// module at a version below fix's.
func requiresBelow(file string, contents []byte, fix module.Version) (bool, error) {
	f, err := modfile.Parse(file, contents, nil)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", file, err)
	}

	for _, r := range f.Require {
		if r.Mod.Path == fix.Path {
			return semver.Compare(r.Mod.Version, fix.Version) < 0, nil
		}
	}

	return false, nil
}

// movableIn returns the requirements a vulnerability fix may move in each of
// mods, by its directory, and all of them once each, in the order found.
func movableIn(
	ctx context.Context, source *dagger.Directory, mods []workspace.GoModule,
) (map[string][]osv.Package, []osv.Package, error) {
	requires := map[string][]osv.Package{}

	var all []osv.Package

	seen := map[osv.Package]bool{}

	for _, m := range mods {
		pkgs, err := goModMovable(ctx, source, m.Path)
		if err != nil {
			return nil, nil, err
		}

		requires[m.Path] = pkgs
		for _, p := range pkgs {
			if !seen[p] {
				seen[p] = true
				all = append(all, p)
			}
		}
	}

	return requires, all, nil
}

// goModMovable returns the requirements of the go.mod in dir of source that a
// vulnerability fix may move, as movable says.
func goModMovable(
	ctx context.Context, source *dagger.Directory, dir string,
) ([]osv.Package, error) {
	file := path.Join(dir, "go.mod")

	contents, err := source.File(file).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	return movable(file, []byte(contents))
}

// movable returns the requirements of file, a go.mod with contents, that a
// vulnerability fix may move: every one but those it replaces and the Dagger
// SDK.
func movable(file string, contents []byte) ([]osv.Package, error) {
	f, err := modfile.Parse(file, contents, nil)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}

	replaced := map[string]bool{}
	for _, r := range f.Replace {
		replaced[r.Old.Path] = true
	}

	var pkgs []osv.Package

	for _, r := range f.Require {
		if replaced[r.Mod.Path] || r.Mod.Path == daggerSDK {
			continue
		}

		pkgs = append(pkgs, osv.Package{Ecosystem: osv.Go, Name: r.Mod.Path, Version: r.Mod.Version})
	}

	return pkgs, nil
}

// release returns the version go get moves mod to for fix, a version osv.dev
// writes without its v: fix itself when it is tagged, or else the first tagged
// release at or above it from the module proxy, or "" while there is none.
func release(ctx context.Context, client *http.Client, mod, fix string) (string, error) {
	fix = "v" + fix
	if !module.IsPseudoVersion(fix) {
		return fix, nil
	}

	escaped, err := module.EscapePath(mod)
	if err != nil {
		return "", err
	}

	list, _, err := khcore.Get(ctx, client, proxy+"/"+escaped+"/@v/list", nil, proxyLimit)
	if err != nil {
		return "", fmt.Errorf("list %s: %w", mod, err)
	}

	return firstRelease(strings.Fields(string(list)), fix), nil
}

// firstRelease returns the smallest of versions, tagged releases, that is not a
// prerelease and is at or above fix, or "" when none is.
func firstRelease(versions []string, fix string) string {
	best := ""

	for _, v := range versions {
		if !semver.IsValid(v) || semver.Prerelease(v) != "" || semver.Compare(v, fix) < 0 {
			continue
		}

		if best == "" || semver.Compare(v, best) < 0 {
			best = v
		}
	}

	return best
}
