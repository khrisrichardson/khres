// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"go/version"
	"net/http"
	"net/url"
	"slices"
	"strings"

	clirelease "github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/sigstore"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"golang.org/x/mod/semver"

	"dagger.io/dagger/core"

	"dagger/generate/internal/dagger"
	gotool "dagger/generate/internal/dagger/clients/golang"
	"dagger/generate/internal/dagger/clients/wolfi"
)

// Ways a tool module installs its CLI: auto, the first of the next three
// that qualifies, from the most preferred, and npm, which is only ever asked
// for by name.
const (
	installAuto    = "auto"
	installWolfi   = record.InstallWolfi
	installRelease = record.InstallRelease
	installSource  = record.InstallSource
	installNpm     = record.InstallNpm
)

// asset is a release asset a module pins: tag@digest, and its file name.
type asset struct {
	Value, Name string
}

// choose fills in how t installs its CLI. Auto takes the first form that qualifies:
// a Wolfi package of the release, then a signed GitHub release asset, then a build
// from source. A form asked for by name must qualify, or Tool fails, saying why.
// token authenticates the release lookup.
func choose(ctx context.Context, t *tool, install string, token *dagger.Secret) error {
	forms := map[string]func(context.Context, *tool) error{
		installWolfi: fromWolfi,
		installRelease: func(ctx context.Context, t *tool) error {
			return fromRelease(ctx, t, token, latestRelease)
		},
	}

	switch install {
	case installSource:
		t.Install = installSource

		return nil
	case installWolfi, installRelease:
		if err := forms[install](ctx, t); err != nil {
			return fmt.Errorf("install %s: %w", install, err)
		}

		t.Install = install

		return nil
	case installAuto:
		// A form that does not qualify gives way to the next; one that cannot be
		// checked, such as when the network fails, fails the run rather than
		// quietly falling back to a build from source.
		for _, form := range []string{installWolfi, installRelease} {
			err := forms[form](ctx, t)
			if err == nil {
				t.Install = form

				return nil
			}

			if !errors.Is(err, errUnqualified) {
				return fmt.Errorf("install %s: %w", form, err)
			}
		}

		t.Install = installSource

		return nil
	}

	return fmt.Errorf("install %q: want %q, %q, %q or %q",
		install, installAuto, installWolfi, installRelease, installSource)
}

// errUnqualified marks why an install form does not qualify, as distinct from a
// failure to find out.
var errUnqualified = errors.New("does not qualify")

// unqualified returns an error saying why an install form does not qualify.
func unqualified(format string, a ...any) error {
	return fmt.Errorf("%w: %s", errUnqualified, fmt.Sprintf(format, a...))
}

// fromWolfi qualifies a Wolfi package that ships t's pinned release, named after the
// CLI or after the CLI and its major version, such as cosign-3, and built with a Go no
// older than the workspace's.
func fromWolfi(ctx context.Context, t *tool) error {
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

// runtimePins returns the packages names, each at the latest version latest
// reads, for a CLI to run with besides itself, sorted by name. cli, the
// package that provides the CLI when it has one, must not be among them.
func runtimePins(
	ctx context.Context, names []string, cli string,
	latest func(context.Context, string) (string, error),
) ([]pin, error) {
	var pins []pin

	for _, name := range names {
		if name == cli {
			return nil, fmt.Errorf("packages: %s already provides the CLI", name)
		}

		if slices.ContainsFunc(pins, func(p pin) bool { return p.Name == name }) {
			return nil, fmt.Errorf("packages: %s is named twice", name)
		}

		pinned, err := latest(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("packages: %w", err)
		}

		pins = append(pins, pin{Name: name, Version: pinned})
	}

	slices.SortFunc(pins, func(a, b pin) int { return strings.Compare(a.Name, b.Name) })

	return pins, nil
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
func wolfiPackage(ctx context.Context, t *tool, name string) (string, error) {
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
func olderGo(ctx context.Context, t *tool, bin *dagger.File) (string, error) {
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
// env.yaml pins, whether or not Wolfi ships a later one, as pinnedRelease does
// a release.
func pinnedWolfi(ctx context.Context, t *tool) error {
	reason, err := olderGo(ctx, t, wolfiBinary(t))
	if err != nil {
		return fmt.Errorf("%s %s: %w", t.Apk, t.ApkVersion, err)
	}

	if reason != "" {
		return unqualified("%s: %s", t.Apk, reason)
	}

	return nil
}

// wolfiBinary returns the binary of t's Wolfi package at its pinned version.
func wolfiBinary(t *tool) *dagger.File {
	return wolfi.New().Container(wolfi.WolfiContainerOpts{
		Packages: []string{t.Apk + "=" + t.ApkVersion},
	}).File(t.BinPath)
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
// all with sha256 digests, and the amd64 bundle signed keyless by a GitHub Actions
// workflow of the repository at that tag. The module pins each asset's digest;
// who must sign it is not the module's to declare.
func fromRelease(ctx context.Context, t *tool, token *dagger.Secret, find lookup) error {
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

	if err := signedByCI(ctx, t, repo, digests, suffix); err != nil {
		return err
	}

	t.Release = releaseOf(t)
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

// releaseAssets returns the linux-amd64 and linux-arm64 assets of t's release, which
// must each have a digest and a Sigstore bundle, named with suffix, with one too.
func releaseAssets(t *tool, digests map[string]string, suffix string) ([]asset, error) {
	var assets []asset

	for _, arch := range []string{"amd64", "arm64"} {
		name := t.Bin + "-linux-" + arch
		if digests[name] == "" || digests[name+suffix] == "" {
			return nil, unqualified("%s has no %s and %s with digests", t.Ref, name, name+suffix)
		}

		assets = append(assets, asset{t.Ref + "@" + digests[name], name})
	}

	return assets, nil
}

// signedByCI checks that the amd64 bundle of t's release, named with suffix, is
// signed keyless by a GitHub Actions workflow of repo at t's tag. Only a release
// its own CI signed qualifies.
func signedByCI(
	ctx context.Context, t *tool, repo string, digests map[string]string, suffix string,
) error {
	name := t.Bin + "-linux-amd64" + suffix
	owner, project, _ := strings.Cut(repo, "/")
	bundle := clirelease.Asset{Owner: owner, Repo: project, Name: name, Tag: t.Ref}

	contents, err := core.HTTP(bundle.URL(), dagger.HTTPOpts{Checksum: digests[name]}).Contents(ctx)
	if err != nil {
		return fmt.Errorf("read the amd64 bundle: %w", err)
	}

	b, err := sigstore.Parse([]byte(contents))
	if err != nil {
		return unqualified("the amd64 bundle: %v", err)
	}

	identity, issuer, err := sigstore.Signer(b)
	if err != nil {
		return unqualified("the amd64 bundle: %v", err)
	}

	if !sigstore.SignedByWorkflow(identity, issuer, repo, t.Ref) {
		return unqualified("signed by %s from %s, not by a workflow of %s at %s",
			identity, issuer, repo, t.Ref)
	}

	return nil
}

// assetSetter returns the setter of the tag and digest of the asset name of
// the latest release of repo, owner/name.
func assetSetter(repo, name string) string { return record.AssetSetter(repo, name) }

// sourceSetter returns the setter of the tag of the Git repository at URL repo.
func sourceSetter(repo string) string { return record.SourceSetter(repo) }

// releaseOf returns the GitHub repository of t's releases, owner/name.
func releaseOf(t *tool) string {
	return strings.TrimPrefix(t.Repo, "https://github.com/")
}
