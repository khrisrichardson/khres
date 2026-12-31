// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	pathpkg "path"
	"slices"
	"strings"

	"chainguard.dev/apko/pkg/apk/apk"
	"chainguard.dev/apko/pkg/build/types"
	pkglock "chainguard.dev/apko/pkg/lock"
	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/wolfi/internal/dagger"
)

// lockFile is the lock of the build base, in apko's lock format: every package
// the build base holds, the closure of the packages pinned.go pins on the
// pinned wolfi-base, by architecture, with its version and checksum.
const lockFile = "apk.lock.json"

// lockFiles is what Lock reads, pinned.go, and writes, the lock, which it
// derives from pinned.go and the lock it wrote before rather than from the rest
// of the workspace. Every module's pins are a superset of this module's, since a
// pattern cannot name only the files of the declaring module.
var lockFiles = declaration.Files{
	Inputs: pins.ModuleFiles,
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, InModule: true, Paths: []string{lockFile},
	}},
}

// lockPlatforms are the platforms the lock resolves the build base for, by the
// architecture apk names each: those Wolfi builds its packages for.
var lockPlatforms = []core.Platform{"linux/amd64", "linux/arm64"}

// The files of the pinned image that say how its apk resolves: the
// constraints of the packages it holds, the repositories it reads and the keys
// that sign them.
const (
	worldFile        = "/etc/apk/world"
	repositoriesFile = "/etc/apk/repositories"
	keysDirectory    = "/etc/apk/keys"
)

// Lock writes apk.lock.json, the closure of the build base's pinned packages.
//
// The closure is that of the Wolfi packages pinned.go pins on the pinned
// wolfi-base, for each architecture Wolfi builds. It resolves with apko's
// resolver, from the repositories, signing keys and pinned packages of the
// image, as the image's apk would resolve an apk add of the pinned packages.
// It keeps every version the lock already holds that the pins still allow, so
// the lock follows pinned.go, not the index, and its stale check fails only
// when a pin moved and the lock did not, or when the lock lacks a package the
// closure needs. BuildBase installs exactly what the lock holds.
//
// It reads pinned.go as the workspace holds it, not the copy built into this
// module, so it follows a pin a reconcile moved earlier in the same run. In a
// workspace that doesn't hold this module it writes nothing.
// +generate
func (*Wolfi) Lock(ctx context.Context, ws *dagger.Workspace) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, lockFiles, &cs, &err)

	src := lockFiles.Source(ws)

	held, err := lockFiles.HoldsDaggerModule(ctx, ws)
	if err != nil {
		return nil, err
	}

	if !held {
		return src.Changes(src), nil
	}

	dir, err := declaration.DaggerModuleDir(ctx)
	if err != nil {
		return nil, err
	}

	var previous pkglock.Lock

	file := pathpkg.Join(dir, lockFile)

	exists, err := src.Exists(ctx, file)
	if err != nil {
		return nil, err
	}

	if exists {
		if previous, err = readLock(ctx, src.File(file)); err != nil {
			return nil, err
		}
	}

	marked, err := pins.MarkedIn(ctx, directory.Tree{Directory: src}, dir)
	if err != nil {
		return nil, err
	}

	base, err := baseOf(dir, marked)
	if err != nil {
		return nil, err
	}

	named, err := wolfios.PackagesOf(marked)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}

	lock, err := resolveLock(ctx, base, named, pinsChecksum(base, named),
		func(arch string) map[string]string { return lockedFor(&previous, arch) })
	if err != nil {
		return nil, err
	}

	contents, err := marshalLock(&lock)
	if err != nil {
		return nil, err
	}

	out := core.NewDirectory().WithNewFile(lockFile, string(contents)).File(lockFile)

	return lockFiles.WithDaggerModuleFile(ctx, ws, lockFile, out)
}

// resolveLock returns the lock of named, packages as name=version, on the
// pinned wolfi-base, base, for every platform of lockPlatforms, with checksum
// as the checksum of what it is resolved from. It keeps the version held
// returns for an architecture of each package the pins allow it for.
func resolveLock(
	ctx context.Context, base string, named []string, checksum string,
	held func(arch string) map[string]string,
) (pkglock.Lock, error) {
	lock := pkglock.Lock{
		Version: "v1",
		Config:  &pkglock.Config{Name: pins.GoFile, DeepChecksum: checksum},
		Contents: pkglock.LockContents{
			Keyrings:                []pkglock.LockKeyring{},
			BuildRepositories:       []pkglock.LockRepo{},
			RuntimeOnlyRepositories: []pkglock.LockRepo{},
		},
	}

	for _, platform := range lockPlatforms {
		arch := apkArchitecture(platform)

		world, repositories, keys, err := baseConfig(ctx, base, platform)
		if err != nil {
			return pkglock.Lock{}, err
		}

		indexes, err := readIndexes(ctx, repositories, keys, arch)
		if err != nil {
			return pkglock.Lock{}, err
		}

		packages, err := resolve(ctx, apk.BuildPkgResolver(ctx, indexes),
			slices.Concat(world, named), held(arch))
		if err != nil {
			return pkglock.Lock{}, fmt.Errorf("resolve %s for %s: %w", strings.Join(named, " "), arch, err)
		}

		lock.Contents.Packages = append(lock.Contents.Packages, packages...)

		for _, repository := range repositories {
			lock.Contents.Repositories = append(lock.Contents.Repositories, pkglock.LockRepo{
				Name:         strings.TrimPrefix(repository, "https://") + "/" + arch,
				URL:          apk.IndexURL(repository, arch),
				Architecture: arch,
			})
		}
	}

	return lock, nil
}

// baseConfig returns what apk resolves from in the pinned wolfi-base, base, for
// platform, as apkConfig does.
func baseConfig(
	ctx context.Context, base string, platform core.Platform,
) (world, repositories []string, keys map[string][]byte, err error) {
	image := core.NewContainer(core.ContainerOpts{Platform: platform}).From(baseSetter + ":" + base)

	if world, repositories, keys, err = apkConfig(ctx, image); err != nil {
		return nil, nil, nil, fmt.Errorf("%s for %s: %w", baseSetter, platform, err)
	}

	return world, repositories, keys, nil
}

// readIndexes returns the index of each of repositories for arch, once one of keys
// verifies its signature.
func readIndexes(
	ctx context.Context, repositories []string, keys map[string][]byte, arch string,
) ([]apk.NamedIndex, error) {
	indexes, err := apk.GetRepositoryIndexes(ctx, repositories, keys, arch,
		apk.WithHTTPClient(fetch.RetryClient))
	if err != nil {
		return nil, fmt.Errorf("read the indexes for %s: %w", arch, err)
	}

	return indexes, nil
}

// apkConfig returns what image's apk resolves from: the constraints of its
// world, its repositories, and its signing keys by file name.
func apkConfig(
	ctx context.Context, image *core.Container,
) (world, repositories []string, keys map[string][]byte, err error) {
	if world, err = lines(ctx, image.File(worldFile)); err != nil {
		return nil, nil, nil, err
	}

	if repositories, err = lines(ctx, image.File(repositoriesFile)); err != nil {
		return nil, nil, nil, err
	}

	names, err := image.Directory(keysDirectory).Entries(ctx)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list %s: %w", keysDirectory, err)
	}

	keys = make(map[string][]byte, len(names))
	for _, name := range names {
		key, err := image.File(pathpkg.Join(keysDirectory, name)).Contents(ctx)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("read %s: %w", name, err)
		}

		keys[name] = []byte(key)
	}

	return world, repositories, keys, nil
}

// lines returns the lines of file that hold more than space or a # comment.
func lines(ctx context.Context, file *core.File) ([]string, error) {
	contents, err := file.Contents(ctx)
	if err != nil {
		return nil, err
	}

	var out []string

	scanner := bufio.NewScanner(strings.NewReader(contents))
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read the lines: %w", err)
	}

	return out, nil
}

// resolve returns the closure of constraints, each a package name with an
// optional version, as resolver resolves it, one lock entry per package,
// sorted by name. Of a package constraints do not name, it keeps the version
// held names, as long as the closure resolves with it, so a lock moves only
// where a pin moved. A package held that the closure no longer needs is
// dropped.
func resolve(
	ctx context.Context, resolver *apk.PkgResolver, constraints []string, held map[string]string,
) ([]pkglock.LockPkg, error) {
	named := make(map[string]bool, len(constraints))
	for _, c := range constraints {
		named[apk.ResolvePackageNameVersionPin(c).Name] = true
	}

	keep := func(p *apk.RepositoryPackage) bool {
		version, ok := held[p.Name]

		return named[p.Name] || !ok || p.Version == version
	}

	resolved, _, err := resolver.Filtered(keep).
		GetPackagesWithDependenciesByArch(ctx, constraints, nil)
	if err != nil {
		// A moved pin can need a package at a version the lock does not hold,
		// so resolve as if there were no lock.
		resolved, _, err = resolver.GetPackagesWithDependenciesByArch(ctx, constraints, nil)
		if err != nil {
			return nil, fmt.Errorf("resolve the packages: %w", err)
		}
	}

	out := make([]pkglock.LockPkg, 0, len(resolved))
	for _, p := range resolved {
		out = append(out, pkglock.LockPkg{
			Name:         p.Name,
			URL:          p.URL(),
			Version:      p.Version,
			Architecture: p.Arch,
			Checksum:     p.ChecksumString(),
		})
	}

	slices.SortFunc(out, func(a, b pkglock.LockPkg) int { return strings.Compare(a.Name, b.Name) })

	return out, nil
}

// lockedFor returns the version lock holds of each package for arch, by name.
func lockedFor(lock *pkglock.Lock, arch string) map[string]string {
	out := map[string]string{}

	for i := range lock.Contents.Packages {
		if p := &lock.Contents.Packages[i]; p.Architecture == arch {
			out[p.Name] = p.Version
		}
	}

	return out
}

// pinsChecksum returns the checksum of what the lock is resolved from: the
// pinned wolfi-base, base, and the packages pinned.go pins, as name=version,
// written as apko writes a lock's checksum. A lock whose checksum differs was
// resolved for other pins.
func pinsChecksum(base string, named []string) string {
	pinned := slices.Concat([]string{baseSetter + ":" + base}, named)
	sum := sha256.Sum256([]byte(strings.Join(pinned, "\n")))

	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
}

// errStaleLock is locked's error for a lock resolved for other pins than
// pinned.go's.
var errStaleLock = errors.New(lockFile + " was resolved for other pins than pinned.go's: " +
	"run the wolfi module's lock generator")

// locked returns the packages lock holds for arch, as the name=version apk add
// takes, sorted. It fails with stale when lock was resolved from other than
// what checksum is the checksum of, when it lacks a package of named, packages
// as name=version, at its version, and when it holds nothing for arch.
func locked(
	lock *pkglock.Lock, arch, checksum string, named []string, stale error,
) ([]string, error) {
	if lock.Config == nil || lock.Config.DeepChecksum != checksum {
		return nil, stale
	}

	versions := lockedFor(lock, arch)
	if len(versions) == 0 {
		return nil, fmt.Errorf("%s holds no package for %s: %w", lockFile, arch, stale)
	}

	for _, pin := range named {
		name, version, _ := strings.Cut(pin, "=")
		if versions[name] != version {
			return nil, fmt.Errorf("%s lacks %s: %w", lockFile, pin, stale)
		}
	}

	out := make([]string, 0, len(versions))
	for name, version := range versions {
		out = append(out, name+"="+version)
	}

	slices.Sort(out)

	return out, nil
}

// readLock parses file, a lock in apko's format.
func readLock(ctx context.Context, file *core.File) (pkglock.Lock, error) {
	contents, err := file.Contents(ctx)
	if err != nil {
		return pkglock.Lock{}, err
	}

	var lock pkglock.Lock
	if err := json.Unmarshal([]byte(contents), &lock); err != nil {
		return pkglock.Lock{}, fmt.Errorf("parse %s: %w", lockFile, err)
	}

	return lock, nil
}

// marshalLock returns lock as apko writes it, indented, with a final newline.
func marshalLock(lock *pkglock.Lock) ([]byte, error) {
	b, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode the lock: %w", err)
	}

	return append(b, '\n'), nil
}

// buildBaseLayer returns the packages the lock holds for the default
// platform's architecture, the build-base layer, as the name=version apk add
// takes, once it checks the lock was resolved for pinned.go's pins, or, when it
// was not, the packages pinned.go pins, as baseLayer says.
func buildBaseLayer(ctx context.Context) ([]string, error) {
	platform, err := core.DefaultPlatform(ctx)
	if err != nil {
		return nil, fmt.Errorf("resolve default platform: %w", err)
	}

	lock, err := ownLock(ctx)
	if err != nil {
		return nil, err
	}

	layer, err := locked(
		&lock, apkArchitecture(platform), pinsChecksum(wolfiBasePin, wolfiPackages), wolfiPackages,
		errStaleLock)

	return baseLayer(layer, err, wolfiPackages)
}

// baseLayer returns layer, what the lock holds of the build base, or, when err
// says the lock is stale, named, the packages pinned.go pins, unlocked, with a
// line on stderr naming the generator that rewrites the lock. They do not
// fail, as installed's do not: every module that compiles C builds on this
// layer, so a stale lock, such as a wolfi-base bump leaves, would fail each of
// them before the lock generator rewrites it in the same reconcile. The
// reconcile's stale check holds the lock in the tree to pinned.go's pins.
func baseLayer(layer []string, err error, named []string) ([]string, error) {
	if errors.Is(err, errStaleLock) {
		fmt.Fprintf(os.Stderr, "%v; installing %s unlocked\n", err, strings.Join(named, " "))

		return named, nil
	}

	return layer, err
}

// ownLock returns this module's lock, that of the build base.
func ownLock(ctx context.Context) (pkglock.Lock, error) {
	return readLock(ctx, core.NewCurrentModule().Source().File(lockFile))
}

// apkArchitecture returns the architecture apk names platform's, such as
// x86_64 for linux/amd64.
func apkArchitecture(platform core.Platform) string {
	_, architecture, _ := strings.Cut(string(platform), "/")

	return types.ParseArchitecture(architecture).ToAPK()
}
