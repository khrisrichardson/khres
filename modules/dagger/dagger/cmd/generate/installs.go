// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"dagger.io/dagger/core"

	clirelease "github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	record "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/cli"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/hold"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/dagger-generate/internal/dagger"
	vulnvalidate "dagger/dagger-generate/internal/dagger/clients/vuln-validate"
	"dagger/dagger-generate/internal/dagger/clients/wolfi"
)

// envFile is a toolchain module's pins, beside its record.
const envFile = "env.yaml"

// builtFromSource heads the comment above a source pin that says why the CLI
// is built from source, which docs/gaps.md is generated from.
const builtFromSource = "# Built from source: "

// stdlib is the module govulncheck names Go's standard library by.
const stdlib = "stdlib"

// installsFiles is what Installs reads and writes, beside each record: the
// install form the record holds, and which pins env.yaml holds for it, not the
// value of a pin it keeps. It reads the network: Wolfi, GitHub's releases and
// the vulnerability database.
var installsFiles = declaration.Files{
	Outputs: []declaration.Output{
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{record.File}, Part: declaration.Field("install"),
		},
		{
			Kind: declaration.Shared, Beside: "**/" + record.File,
			Paths: []string{envFile}, Part: khrespins.PinLines(),
		},
	},
	Network: true,
}

// Installs chooses again how each toolchain module installs its CLI.
//
// Toolchain chooses a module's form once, when it writes it: the first that
// qualifies of a Wolfi package of the pinned release, a signed GitHub release
// asset, and a build from source. What qualifies changes: Wolfi packages a
// release, a project starts signing, or a prebuilt binary turns out to reach
// a known vulnerability. So Installs chooses again, at the release env.yaml
// pins, for each module whose form was chosen rather than asked for by name,
// and adds a test: a Wolfi package or release asset whose binary reaches a
// vulnerability that a tagged release fixes does not qualify, as
// vuln-validate's fixes finds them. A build from source then raises each
// module that fix names to its fixed version, as the record's floors, and
// env.yaml says why above its pin. Once the prebuilt form qualifies again it
// comes first, so the module goes back to it, and the floors and the reason
// go with the source pin. It writes the record's install form, which
// Toolchains writes the module from, and the CLI's pins in env.yaml, which
// the pin transformers keep current from then on.
// +generate
func (m *DaggerGenerate) Installs(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, installsFiles, &cs, &err)

	src, err := directory.Resolved(ctx, ws, installsFiles)
	if err != nil {
		return nil, err
	}

	files, err := src.Glob(ctx, "**/"+record.File)
	if err != nil {
		return nil, fmt.Errorf("find %s files: %w", record.File, err)
	}

	slices.Sort(files)

	out := src
	for _, file := range files {
		if out, err = reinstall(ctx, out, file, m.GitHubToken); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}

	return out.Changes(src), nil
}

// reinstall returns src with the toolchain module recorded at file installing
// its CLI the way rechoose finds, when its form was chosen. token authenticates
// the release lookup.
func reinstall(
	ctx context.Context, src *dagger.Directory, file string, token *dagger.Secret,
) (*dagger.Directory, error) {
	r, err := readRecord(ctx, src, file)
	if err != nil || !r.Install.Chosen() {
		return src, err
	}

	was, err := fromRecord(r, recordProject(file))
	if err != nil {
		return nil, err
	}

	envPath := path.Join(path.Dir(file), envFile)

	env, err := src.File(envPath).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", envPath, err)
	}

	if was.Ref, err = pinnedRef(was, env); err != nil {
		return nil, err
	}

	now, why, err := rechoose(ctx, was, r.CLI.Pkg, token)
	if err != nil {
		return nil, err
	}

	installed := recordOf(now, r.CLI.Pkg, r.CLI.Name, false).Install

	newEnv, err := withPins(env, was, now, why)
	if err != nil {
		return nil, err
	}

	if !sameInstall(&r.Install, &installed) {
		r.Install = installed

		rec, err := record.Marshal(r)
		if err != nil {
			return nil, err
		}

		src = src.WithNewFile(file, record.Header+rec)
	}

	if newEnv != env {
		src = src.WithNewFile(envPath, newEnv)
	}

	return src, nil
}

// sameInstall reports whether a and b install the same way.
func sameInstall(a, b *record.Install) bool {
	x, errA := record.Marshal(&record.Record{Install: *a})
	y, errB := record.Marshal(&record.Record{Install: *b})

	return errA == nil && errB == nil && x == y
}

// reason is why a CLI is built from source: the vulnerabilities its prebuilt
// binaries reach, or, when they reach none, why no prebuilt form qualifies.
type reason struct {
	text       string
	vulnerable bool
}

// rechoose returns how t, at its pinned release, installs its CLI now: the
// first of a Wolfi package and a release asset that qualifies and whose binary
// reaches no vulnerability a tagged release fixes, else a build from source,
// with the floors those vulnerabilities call for, and why. pkg is the CLI's
// main package, as its record has it, and token authenticates the release lookup.
func rechoose(
	ctx context.Context, t *toolchain, pkg string, token *dagger.Secret,
) (*toolchain, reason, error) {
	forms := installForms(token)

	var reached, unqualifiedBy []string

	floors := map[string]string{}

	for _, form := range []string{installWolfi, installRelease} {
		c := *t
		c.Floors, c.Commit = nil, ""

		err := forms[form](ctx, &c)
		if errors.Is(err, errUnqualified) {
			msg := strings.TrimPrefix(err.Error(), errUnqualified.Error()+": ")
			unqualifiedBy = append(unqualifiedBy, form+": "+msg)

			continue
		}

		if err != nil {
			return nil, reason{}, fmt.Errorf("install %s: %w", form, err)
		}

		fixes, err := prebuiltFixes(ctx, &c, form)
		if err != nil {
			return nil, reason{}, fmt.Errorf("install %s: %w", form, err)
		}

		if len(fixes) == 0 {
			c.Install = form

			return &c, reason{}, nil
		}

		reached = append(reached, reachedReason(&c, form, fixes))
		raise(floors, fixes)
	}

	c := *t

	c.Install, c.Floors = installSource, nil
	if len(floors) > 0 {
		c.Floors = floors
	}

	if t.Install != installSource {
		var err error
		if c.Ref, c.Commit, c.Module, c.Pkg, err = resolve(ctx, t.Repo, t.Ref, "", pkg); err != nil {
			return nil, reason{}, err
		}
	}

	if len(reached) > 0 {
		return &c, reason{text: strings.Join(reached, "; "), vulnerable: true}, nil
	}

	return &c, reason{text: "no prebuilt form qualifies: " + strings.Join(unqualifiedBy, "; ")}, nil
}

// fix is a vulnerability a binary reaches that a tagged release fixes, with
// the module and version that fix it, as vuln-validate's fixes finds it.
type fix struct {
	id, module, version string
}

// prebuiltFixes returns what vuln-validate finds the linux/amd64 binary of t,
// installed in form, reaching that a tagged release fixes.
func prebuiltFixes(ctx context.Context, t *toolchain, form string) ([]fix, error) {
	var bin *dagger.File
	if form == installWolfi {
		bin = wolfi.New().Apk(t.Apk).File(t.BinPath)
	} else {
		a := t.Assets[0]
		tag, digest, _ := strings.Cut(a.Value, "@")
		owner, repo, _ := strings.Cut(t.Release, "/")
		u := clirelease.Asset{Owner: owner, Repo: repo, Name: a.Name, Tag: tag}
		bin = core.HTTP(u.URL(), dagger.HTTPOpts{Checksum: digest, Permissions: 0o755})
	}

	found, err := vulnvalidate.New().Fixes(ctx, bin)
	if err != nil {
		return nil, err
	}

	fixes := make([]fix, len(found))
	for i := range found {
		f := &fixes[i]
		if f.id, err = found[i].Vulnerability(ctx); err != nil {
			return nil, err
		}

		if f.module, err = found[i].Module(ctx); err != nil {
			return nil, err
		}

		if f.version, err = found[i].Version(ctx); err != nil {
			return nil, err
		}
	}

	return fixes, nil
}

// raise raises floors, by module, to each fix's version: the least each module
// may be built at to reach none of them. Go's standard library is no module a
// build can raise; a build from source uses the workspace's Go.
func raise(floors map[string]string, fixes []fix) {
	for _, f := range fixes {
		if f.module == stdlib {
			continue
		}

		if v, ok := floors[f.module]; !ok || semver.Compare(f.version, v) > 0 {
			floors[f.module] = f.version
		}
	}
}

// reachedReason says which vulnerabilities t's binary, installed in form,
// reaches, and what fixes them, as in "its v1.14.8 release reaches
// GO-2026-7051 and GO-2026-7052, which golang.org/x/net v0.64.0 fixes".
func reachedReason(t *toolchain, form string, fixes []fix) string {
	what := "its " + t.Ref + " release"
	if form == installWolfi {
		what = "its Wolfi package " + t.Apk + " " + t.ApkVersion
	}

	var ids []string

	byModule := map[string]string{}

	for _, f := range fixes {
		if !slices.Contains(ids, f.id) {
			ids = append(ids, f.id)
		}

		if v, ok := byModule[f.module]; !ok || semver.Compare(f.version, v) > 0 {
			byModule[f.module] = f.version
		}
	}

	var by []string

	for _, m := range slices.Sorted(maps.Keys(byModule)) {
		if m == stdlib {
			by = append(by, "Go "+strings.TrimPrefix(byModule[m], "v"))

			continue
		}

		by = append(by, m+" "+byModule[m])
	}

	verb := "fixes"
	if len(by) > 1 {
		verb = "fix"
	}

	return what + " reaches " + series(ids) + ", which " + series(by) + " " + verb
}

// series joins items as prose: "a", "a and b", "a, b and c".
func series(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}

	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// cliSetters returns the setters env.yaml pins t's CLI by, in its form.
func cliSetters(t *toolchain) []string {
	switch t.Install {
	case installWolfi:
		return []string{wolfios.Setter(t.Apk)}
	case installRelease:
		return []string{
			assetSetter(t.Release, t.Bin+"-linux-amd64"), assetSetter(t.Release, t.Bin+"-linux-arm64"),
		}
	}

	return []string{sourceSetter(t.Repo)}
}

// pinnedRef returns the release env, a module's env.yaml, pins t's CLI at: the
// tag of its source or release asset pin, or the release its Wolfi package
// ships.
func pinnedRef(t *toolchain, env string) (string, error) {
	setters := cliSetters(t)

	for line := range strings.SplitSeq(env, "\n") {
		pins, ok := khrespins.Parse(line)
		if !ok {
			continue
		}

		for i := range pins {
			if pins[i].Setter != setters[0] {
				continue
			}

			value := pins[i].Pinned()
			if t.Install == installWolfi {
				return wolfios.ReleaseTag(value)
			}

			tag, _, _ := strings.Cut(value, "@")

			return tag, nil
		}
	}

	return "", fmt.Errorf("%s pins no %s", envFile, setters[0])
}

// withPins returns env, a module's env.yaml, pinning now's CLI where it pinned
// was's: the lines of was's pins, and the comments right above them, give way
// to now's pins, under why for a build from source. A module that was and is
// built from source, reaching no vulnerability, keeps the comment someone
// wrote, unless it names vulnerabilities, which no longer hold. Every other
// line, such as a package the CLI runs with, stays as it was.
func withPins(env string, was, now *toolchain, why reason) (string, error) {
	lines := strings.Split(strings.TrimSuffix(env, "\n"), "\n")
	old := cliSetters(was)
	isPin := func(line string) bool {
		pins, ok := khrespins.Parse(line)

		return ok && slices.ContainsFunc(pins, func(p khrespins.Pin) bool {
			return slices.Contains(old, p.Setter)
		})
	}

	first := slices.IndexFunc(lines, isPin)
	if first < 0 {
		return "", fmt.Errorf("%s pins no %s", envFile, old[0])
	}

	start := first
	for start > 0 && strings.HasPrefix(lines[start-1], "#") {
		start--
	}

	comments := lines[start:first]

	end := first
	for end < len(lines) && isPin(lines[end]) {
		end++
	}

	written := len(comments) > 0 && !slices.ContainsFunc(comments, func(c string) bool {
		return strings.Contains(c, " reaches GO-")
	})

	var head []string

	switch {
	case now.Install != installSource:
	case was.Install == installSource && !why.vulnerable && written:
		head = comments
	default:
		head = []string{builtFromSource + why.text + "."}
	}

	pinned := lines[first:end]

	if was.Install != now.Install {
		r := *now
		r.Runtime = nil

		rendered, err := render("env.yaml.tmpl", &r)
		if err != nil {
			return "", err
		}

		pinned = strings.Split(strings.TrimSuffix(rendered, "\n"), "\n")
	}

	out := slices.Concat(lines[:start], head, pinned, lines[end:])

	return strings.Join(out, "\n") + "\n", nil
}
