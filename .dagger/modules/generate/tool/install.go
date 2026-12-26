// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tool

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"

	"dagger/generate/installs"
	"dagger/generate/tools"
)

// InstallAuto installs a CLI the first way that qualifies: a Wolfi package, a
// release asset, a build from source. npm is only ever asked for by name.
const InstallAuto = "auto"

// withGo fills in t for a Go CLI built as r asks, with the framework it reads its
// commands with, how it is installed, and the Wolfi packages it runs with.
func withGo(ctx context.Context, t *tools.Tool, r *Request, install string, a *Answers) error {
	if err := a.Source(ctx, t, r.Tag, r.Branch, r.Package); err != nil {
		return err
	}

	framework := r.Framework
	if framework == "" {
		var err error
		if framework, err = a.Framework(ctx, t); err != nil {
			return err
		}
	}

	if err := withFramework(t, framework); err != nil {
		return err
	}

	if err := choose(ctx, t, install, a); err != nil {
		return err
	}

	var err error

	t.Runtime, err = runtimePins(ctx, r.Packages, t.Apk, a.WolfiLatest)

	return err
}

// withFramework sets t's framework and the generator that writes its bindings,
// which must read t's flags' types.
func withFramework(t *tools.Tool, framework string) error {
	var err error
	if t.Generator, err = tools.FrameworkGenerator(framework, t.Depth, t.SilentWhenClean); err != nil {
		return err
	}

	t.Framework = framework

	return errors.Join(tools.FlagTypesRead(framework, t.FlagTypes),
		tools.DockerConfigRead(framework, t.DockerConfig))
}

// refInstall returns how a module built from tag or branch installs its CLI,
// given install: a branch is built from source, so it excludes a tag and an
// install form that takes a release.
func refInstall(tag, branch, install string) (string, error) {
	if branch == "" {
		return install, nil
	}

	if tag != "" {
		return "", errors.New("tag and branch are exclusive: a module is built from one ref")
	}

	if install != InstallAuto && install != record.InstallSource {
		return "", fmt.Errorf("install %s: a branch is built from source, "+
			"and the other forms install releases", install)
	}

	return record.InstallSource, nil
}

// choose fills in how t installs its CLI. Auto takes the first form that qualifies:
// a Wolfi package of the release, then a signed GitHub release asset, then a build
// from source. A form asked for by name must qualify, or Tool fails, saying why.
func choose(ctx context.Context, t *tools.Tool, install string, a *Answers) error {
	switch install {
	case record.InstallSource:
		t.Install = record.InstallSource

		return nil
	case record.InstallWolfi, record.InstallRelease:
		if err := a.Qualify[install](ctx, t); err != nil {
			return fmt.Errorf("install %s: %w", install, err)
		}

		t.Install = install

		return nil
	case InstallAuto:
		// A form that does not qualify gives way to the next; one that cannot be
		// checked, such as when the network fails, fails the run rather than
		// quietly falling back to a build from source.
		for _, form := range []string{record.InstallWolfi, record.InstallRelease} {
			err := a.Qualify[form](ctx, t)
			if err == nil {
				t.Install = form

				return nil
			}

			if !errors.Is(err, installs.ErrUnqualified) {
				return fmt.Errorf("install %s: %w", form, err)
			}
		}

		t.Install = record.InstallSource

		return nil
	}

	return fmt.Errorf("install %q: want %q, %q, %q or %q",
		install, InstallAuto, record.InstallWolfi, record.InstallRelease, record.InstallSource)
}

// runtimePins returns the packages names, each at the latest version latest
// reads, for a CLI to run with besides itself, sorted by name. cli, the
// package that provides the CLI when it has one, must not be among them.
func runtimePins(
	ctx context.Context, names []string, cli string,
	latest func(context.Context, string) (string, error),
) ([]tools.Pin, error) {
	var pins []tools.Pin

	for _, name := range names {
		if name == cli {
			return nil, fmt.Errorf("packages: %s already provides the CLI", name)
		}

		if slices.ContainsFunc(pins, func(p tools.Pin) bool { return p.Name == name }) {
			return nil, fmt.Errorf("packages: %s is named twice", name)
		}

		pinned, err := latest(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("packages: %w", err)
		}

		pins = append(pins, tools.Pin{Name: name, Version: pinned})
	}

	slices.SortFunc(pins, func(a, b tools.Pin) int { return strings.Compare(a.Name, b.Name) })

	return pins, nil
}

// npmInstall checks install and npmPackage, which go together, and excludes a
// tag: an npm CLI is pinned at its package's latest version, as the npm pin
// transformer pins it. Install "auto" never chooses npm: nothing in a CLI's Git
// repository says which npm package, if any, publishes it, and a package of
// the same name can be anyone's, so npm is only ever asked for by name.
func npmInstall(tag, install, npmPackage string) error {
	switch {
	case install == record.InstallNpm && npmPackage == "":
		return errors.New("install npm: pass npm-package, the package that publishes the CLI")
	case install != record.InstallNpm && npmPackage != "":
		return fmt.Errorf("npm-package %s: pass install npm", npmPackage)
	case install == record.InstallNpm && tag != "":
		return errors.New("tag: an npm CLI is pinned at its package's latest version")
	}

	return nil
}

// withNpm fills in t for a CLI published as r's npm package, run with r's
// packages, other npm packages, each at its latest version. It is a flag CLI, and
// r's framework may say only that: its commands are not Go, so no bindings
// generator walks them.
func withNpm(ctx context.Context, t *tools.Tool, r *Request, a *Answers) error {
	if r.Framework != "" && r.Framework != record.Flag {
		return fmt.Errorf("framework %s: an npm CLI's commands are not Go, so it is a %q CLI",
			r.Framework, record.Flag)
	}

	if t.GoRuntime {
		return errors.New("go-runtime: an npm CLI runs with Node.js, not in the Go toolchain")
	}

	if err := withFramework(t, record.Flag); err != nil {
		return err
	}

	bin := tools.NpmBin(r.NpmPackage)

	version, err := a.NpmLatest(ctx, r.NpmPackage, bin)
	if err != nil {
		return err
	}

	t.Install, t.Npm, t.NpmVersion, t.Bin = record.InstallNpm, r.NpmPackage, version, bin
	t.Runtime, err = runtimePins(ctx, r.Packages, r.NpmPackage,
		func(ctx context.Context, name string) (string, error) {
			return a.NpmLatest(ctx, name, "")
		})

	return err
}
