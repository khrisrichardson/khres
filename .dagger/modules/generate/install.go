// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"debug/buildinfo"
	"errors"
	"fmt"
	"go/version"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases"
	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases/asset"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/build/steps"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/sigstore"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"github.com/sigstore/sigstore-go/pkg/root"
	"golang.org/x/mod/semver"

	"dagger.io/dagger/core"

	"dagger/generate/installs"
	"dagger/generate/internal/dagger"
	gotool "dagger/generate/internal/dagger/clients/golang"
	"dagger/generate/internal/dagger/clients/wolfi"
	"dagger/generate/tools"
)

// Ways a tool module installs its CLI that this module qualifies, or builds.
const (
	installWolfi   = record.InstallWolfi
	installRelease = record.InstallRelease
	installSource  = record.InstallSource
)

// unqualified returns an error saying why an install form does not qualify.
func unqualified(format string, a ...any) error {
	return fmt.Errorf("%w: %s", installs.ErrUnqualified, fmt.Sprintf(format, a...))
}

// fromWolfi qualifies a Wolfi package that ships t's pinned release, named after the
// CLI or after the CLI and its major version, such as cosign-3, and built with a Go no
// older than the workspace's.
func fromWolfi(ctx context.Context, t *tools.Tool) error {
	major := strings.TrimPrefix(semver.Major(t.Ref), "v")

	var reasons []string

	for _, name := range []string{t.Name, t.Name + "-" + major} {
		reason, err := wolfiPackage(ctx, t, name)
		if err != nil {
			return err
		}

		if reason == "" {
			return nil
		}

		reasons = append(reasons, name+": "+reason)
	}

	return unqualified("%s", strings.Join(reasons, "; "))
}

// wolfiLatest returns the latest version of the Wolfi package name.
func wolfiLatest(ctx context.Context, name string) (string, error) {
	pinned, err := wolfi.New().Apk(name).Version(ctx)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}

	if pinned == "" {
		return "", fmt.Errorf("no Wolfi package %s", name)
	}

	return pinned, nil
}

// wolfiPackage fills in t from the Wolfi package name and returns "", or says why the
// package does not qualify.
func wolfiPackage(ctx context.Context, t *tools.Tool, name string) (string, error) {
	apk := wolfi.New().Apk(name)

	pkgVersion, err := apk.Version(ctx)
	if err != nil {
		return "", err
	}

	if pkgVersion == "" {
		return "Wolfi has no such package", nil
	}

	tag, err := wolfios.ReleaseTag(pkgVersion)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}

	if tag != t.Ref {
		return fmt.Sprintf("it ships %s, not the release %s", tag, t.Ref), nil
	}

	files, err := apk.Files(ctx)
	if err != nil {
		return "", err
	}

	i := slices.IndexFunc(files, func(f string) bool { return strings.HasSuffix(f, "/bin/"+t.Bin) })
	if i < 0 {
		return "it has no bin/" + t.Bin, nil
	}

	binPath := files[i]

	reason, err := olderGo(ctx, t, apk.File(binPath))
	if err != nil {
		return "", fmt.Errorf("%s: %w", binPath, err)
	}

	if reason == "" {
		t.Apk, t.ApkVersion, t.BinPath = name, pkgVersion, binPath
	}

	return reason, nil
}

// olderGo returns "" when bin, t's binary, was built with a Go no older than
// the workspace's, or says which it was built with.
func olderGo(ctx context.Context, t *tools.Tool, bin *dagger.File) (string, error) {
	built, err := gotool.New().BuildVersion(ctx, bin)
	if err != nil {
		return "", err
	}

	if !version.IsValid(built) || version.Compare(built, "go"+t.Go) < 0 {
		return fmt.Sprintf("it was built with %s, older than the workspace's go%s", built, t.Go), nil
	}

	return "", nil
}

// pinnedWolfi qualifies the Wolfi package t is installed from at the version
// pinned.go pins, whether or not Wolfi ships a later one, as pinnedRelease does
// a release.
func pinnedWolfi(ctx context.Context, t *tools.Tool) error {
	reason, err := olderGo(ctx, t, wolfiBinary(t, nil))
	if err != nil {
		return fmt.Errorf("%s %s: %w", t.Apk, t.ApkVersion, err)
	}

	if reason != "" {
		return unqualified("%s: %s", t.Apk, reason)
	}

	return nil
}

// wolfiBinary returns the binary of t's Wolfi package at its pinned version,
// installed from lock, when there is one.
func wolfiBinary(t *tools.Tool, lock *dagger.File) *dagger.File {
	return wolfiContainer(t, lock).File(t.BinPath)
}

// wolfiContainer returns a container with t's Wolfi package at its pinned version,
// installed from lock, when there is one.
func wolfiContainer(t *tools.Tool, lock *dagger.File) *dagger.Container {
	return wolfi.New().Container(wolfi.WolfiContainerOpts{
		Packages: []string{t.Apk + "=" + t.ApkVersion}, Lock: lock,
	})
}

// wolfiSource returns what the Wolfi package t is installed from was built from, and
// how: the commit its SBOM names, beside the one the release's tag names, and what its
// binary records of its version. pkg is the CLI's main package, as its record has it.
func wolfiSource(ctx context.Context, t *tools.Tool, pkg string) (*installs.Built, error) {
	_, tagged, module, main, err := resolve(ctx, t.Repo, t.Ref, "", pkg)
	if err != nil {
		return nil, err
	}

	ctr := wolfiContainer(t, nil)

	sbom, err := ctr.File(wolfios.SBOM(t.Apk, t.ApkVersion)).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the package's SBOM: %w", err)
	}

	commit, err := wolfios.SourceCommit([]byte(sbom), tools.ReleaseOf(t))
	if err != nil {
		return nil, err
	}

	info, err := recorded(ctx, ctr.File(t.BinPath))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", t.BinPath, err)
	}

	variables, err := buildVariables(info, main)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", t.BinPath, err)
	}

	return &installs.Built{
		Commit: commit, Tagged: tagged, Module: module, Main: main,
		Version: info.Main.Version, Variables: variables,
	}, nil
}

// recorded returns what Go recorded of the build of bin, or an error for a binary that
// no Go built.
func recorded(ctx context.Context, bin *dagger.File) (info *debug.BuildInfo, err error) {
	dir, err := os.MkdirTemp("", "buildinfo-")
	if err != nil {
		return nil, err
	}

	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()

	file := filepath.Join(dir, "binary")
	if _, err = bin.Export(ctx, file); err != nil {
		return nil, fmt.Errorf("export the binary: %w", err)
	}

	if info, err = buildinfo.ReadFile(file); err != nil {
		return nil, fmt.Errorf("read how the binary was built: %w", err)
	}

	return info, nil
}

// errRebuild marks a package that a build of its release's source would not be the same
// CLI as.
var errRebuild = errors.New("a build from source would differ from the package")

// pureTags are the build tags that have a command use Go's own resolver and user lookup,
// which a build without cgo, as this repository's are, uses anyway.
var pureTags = []string{"netgo", "osusergo"}

// buildVariables returns the string variables that the build info tells of set. Go
// records none of a binary built with -trimpath, though Wolfi's Go does. It fails with
// errRebuild when that build was of another command than main, a package relative to its
// module, or had build tags that a build from source here does not set.
func buildVariables(info *debug.BuildInfo, main string) (map[string]string, error) {
	if want := path.Join(info.Main.Path, main); info.Path != want {
		return nil, fmt.Errorf("%w: it is of %s, not %s", errRebuild, info.Path, want)
	}

	var ldflags string

	for _, setting := range info.Settings {
		switch setting.Key {
		case "-ldflags":
			ldflags = setting.Value
		case "-tags":
			for tag := range strings.SplitSeq(setting.Value, ",") {
				if !slices.Contains(pureTags, tag) {
					return nil, fmt.Errorf("%w: it has the build tag %s", errRebuild, tag)
				}
			}
		}
	}

	return steps.Variables(ldflags)
}

// lookup finds the GitHub release of repo, owner/name, that a module may pin at
// tag, or says why none qualifies. token, when set, authenticates the read, and
// client, when set, makes it.
type lookup func(
	ctx context.Context, client *http.Client, repo, tag, token string,
) (releases.Release, error)

// latestRelease finds repo's latest release when it is tag: a module Tool
// writes starts at what the project currently ships.
func latestRelease(
	ctx context.Context, client *http.Client, repo, tag, token string,
) (releases.Release, error) {
	latest, found, err := releases.Latest(ctx, client, repo, token)

	switch {
	case err != nil:
		return latest, fmt.Errorf("read the latest release: %w", err)
	case !found:
		return latest, unqualified("%s publishes no release", repo)
	case latest.TagName != tag:
		return latest, unqualified("the latest release is %q, not %s", latest.TagName, tag)
	}

	return latest, nil
}

// pinnedRelease finds repo's release at tag, whether or not a later one is out:
// the release-age floor holds a pin behind the latest on purpose, so that a
// later release is out says nothing about the pinned one.
func pinnedRelease(
	ctx context.Context, client *http.Client, repo, tag, token string,
) (releases.Release, error) {
	r, found, err := releases.ByTag(ctx, client, repo, tag, token)

	switch {
	case err != nil:
		return r, fmt.Errorf("read the release %s: %w", tag, err)
	case !found:
		return r, unqualified("%s publishes no release %s", repo, tag)
	case r.Prerelease:
		return r, unqualified("%s is a prerelease", tag)
	}

	return r, nil
}

// fromRelease qualifies the GitHub release find finds at t's pinned tag,
// with <bin>-linux-amd64 and <bin>-linux-arm64 assets and a Sigstore bundle for each,
// all with sha256 digests, and each it pins signed keyless by a GitHub Actions workflow
// of the repository at that tag. The module pins each asset's digest;
// who must sign it is not the module's to declare.
func fromRelease(ctx context.Context, t *tools.Tool, token *dagger.Secret, find lookup) error {
	u, err := url.Parse(t.Repo)
	if err != nil || u.Host != "github.com" {
		return unqualified("%s is not on github.com", t.Repo)
	}

	repo := strings.TrimPrefix(u.Path, "/")

	digests, err := releaseDigests(ctx, repo, t.Ref, token, find)
	if err != nil {
		return err
	}

	suffix := bundleSuffix(digests, t.Bin+"-linux-amd64")
	if suffix == "" {
		return unqualified("%s has no %s-linux-amd64 Sigstore bundle with a digest", t.Ref, t.Bin)
	}

	assets, err := releaseAssets(t, digests, suffix)
	if err != nil {
		return err
	}

	if err := signedByCI(ctx, t, repo, assets, digests, suffix); err != nil {
		return err
	}

	t.Release = tools.ReleaseOf(t)
	t.Assets = assets

	return nil
}

// releaseDigests returns the sha256 digest of each asset of the GitHub release
// of repo that find finds at tag, by file name. token, when set, authenticates
// the read; it is resolved only here, so a run that looks up no release never
// reads it.
func releaseDigests(
	ctx context.Context, repo, tag string, token *dagger.Secret, find lookup,
) (map[string]string, error) {
	var plain string

	if token != nil {
		var err error
		if plain, err = token.Plaintext(ctx); err != nil {
			return nil, fmt.Errorf("read the GitHub token: %w", err)
		}
	}

	r, err := find(ctx, nil, repo, tag, plain)
	if err != nil {
		return nil, err
	}

	return r.Digests(), nil
}

// bundleSuffix returns the first of sigstore.BundleSuffixes that names a Sigstore bundle of the
// asset name among digests, or "" when none does.
func bundleSuffix(digests map[string]string, name string) string {
	for _, b := range sigstore.BundleSuffixes {
		if digests[name+b] != "" {
			return b
		}
	}

	return ""
}

// releaseAssets returns the assets of t's release for each platform a module pins, those
// a container runs first. Each has a digest and a Sigstore bundle, named with suffix,
// with one too. A release without them for a container's platform does not qualify, and
// one without them for a host's is not pinned for it.
func releaseAssets(t *tools.Tool, digests map[string]string, suffix string) ([]tools.Asset, error) {
	var assets []tools.Asset

	for _, platform := range slices.Concat(tools.ContainerPlatforms, tools.HostPlatforms) {
		name := t.Bin + "-" + platform
		if digests[name] == "" || digests[name+suffix] == "" {
			if slices.Contains(tools.HostPlatforms, platform) {
				continue
			}

			return nil, unqualified("%s has no %s and %s with digests", t.Ref, name, name+suffix)
		}

		assets = append(assets, tools.Asset{
			Value: t.Ref + "@" + digests[name], Name: name,
		})
	}

	return assets, nil
}

// signedByCI verifies that a GitHub Actions workflow of repo at t's tag signed each of assets,
// by the Sigstore bundle beside it, named with suffix. Only a release its own CI signed
// qualifies.
func signedByCI(
	ctx context.Context, t *tools.Tool, repo string, assets []tools.Asset, digests map[string]string,
	suffix string,
) error {
	trusted, err := root.FetchTrustedRoot()
	if err != nil {
		return fmt.Errorf("get Sigstore's trusted root: %w", err)
	}

	for _, a := range assets {
		name := a.Name + suffix

		published, err := asset.Of(repo, name, t.Ref, digests[name])
		if err != nil {
			return fmt.Errorf("name the bundle: %w", err)
		}

		contents, err := core.HTTP(
			published.URL(), dagger.HTTPOpts{Checksum: published.Digest}).Contents(ctx)
		if err != nil {
			return fmt.Errorf("read the bundle: %w", err)
		}

		b, err := sigstore.Parse([]byte(contents))
		if err != nil {
			return unqualified("%s: %v", name, err)
		}

		if err := sigstore.VerifyWorkflow(b, trusted, digests[a.Name], repo, t.Ref); err != nil {
			return unqualified("%s: %v", name, err)
		}
	}

	return nil
}
