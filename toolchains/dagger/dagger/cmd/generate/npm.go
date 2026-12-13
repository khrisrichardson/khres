// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/khrisrichardson/khres/toolchains/npm/cli/pkg/registry"
)

// npmInstall checks install and npmPackage, which go together, and excludes a
// tag: an npm CLI is pinned at its package's latest version, as the npm pin
// transformer pins it. Install "auto" never chooses npm: nothing in a CLI's Git
// repository says which npm package, if any, publishes it, and a package of
// the same name can be anyone's, so npm is only ever asked for by name.
func npmInstall(tag, install, npmPackage string) error {
	switch {
	case install == installNpm && npmPackage == "":
		return errors.New("install npm: pass npm-package, the package that publishes the CLI")
	case install != installNpm && npmPackage != "":
		return fmt.Errorf("npm-package %s: pass install npm", npmPackage)
	case install == installNpm && tag != "":
		return errors.New("tag: an npm CLI is pinned at its package's latest version")
	}

	return nil
}

// npmBin returns the executable an npm CLI is: the name of its package less
// any @scope/.
func npmBin(npmPackage string) string {
	return path.Base(npmPackage)
}

// withNpm fills in t for a CLI published as the npm package npmPackage, run
// with packages, other npm packages, each at its latest version. It is a flag
// CLI, and framework may say only that: its commands are not Go, so no
// bindings generator walks them.
func withNpm(
	ctx context.Context, t *toolchain, framework, npmPackage string, packages []string,
) error {
	if framework != "" && framework != frameworkFlag {
		return fmt.Errorf("framework %s: an npm CLI's commands are not Go, so it is a %q CLI",
			framework, frameworkFlag)
	}

	if t.GoRuntime {
		return errors.New("go-runtime: an npm CLI runs with Node.js, not in the Go toolchain")
	}

	if err := withFramework(ctx, t, frameworkFlag); err != nil {
		return err
	}

	bin := npmBin(npmPackage)

	version, err := npmLatest(ctx, npmPackage, bin)
	if err != nil {
		return err
	}

	t.Install, t.Npm, t.NpmVersion, t.Bin = installNpm, npmPackage, version, bin
	t.Runtime, err = runtimePins(ctx, packages, npmPackage,
		func(ctx context.Context, name string) (string, error) {
			return npmLatest(ctx, name, "")
		})

	return err
}

// npmLatest returns the version the latest dist-tag of the npm package name
// names, which must provide the executable bin unless bin is "".
func npmLatest(ctx context.Context, name, bin string) (string, error) {
	doc, err := (&registry.Registry{}).Document(ctx, name)
	if err != nil {
		return "", err
	}

	version, err := doc.Latest(bin)
	if err != nil {
		return "", fmt.Errorf("npm package %s: %w", name, err)
	}

	return version, nil
}
