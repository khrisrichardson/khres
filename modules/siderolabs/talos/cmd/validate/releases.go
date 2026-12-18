// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/compat"

	"dagger/talos-validate/internal/dagger"
)

// talosImage is the setter of the Talos image a cluster boots from inside Dagger.
const talosImage = "ghcr.io/siderolabs/talos"

// releasesFiles is what Releases reads: the pins.
var releasesFiles = declaration.Files{Inputs: []string{khrespins.Files}}

// Releases fails when talosctl or the boot image is not the clusters' newest Talos.
//
// The boot image is the Talos image a cluster boots from inside Dagger. The
// clusters may run different Talos releases, each pinned by the Talos
// repository's tags; talosctl and the boot image follow the newest of them,
// since talosctl manages older releases and the boot image is what that release
// is tested on. Each is pinned by its own setter, so a release that moves one
// before the others fails here rather than in a boot.
// +check
func (*TalosValidate) Releases(ctx context.Context, ws *dagger.Workspace) error {
	src, err := directory.Resolved(ctx, ws, releasesFiles)
	if err != nil {
		return err
	}

	pins, err := khrespins.Read(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return err
	}

	return behind(pins)
}

// behind fails for each pin of talosctl or the Talos image that names another
// release than the newest of the Talos repository's pins, and when none pins
// that repository.
func behind(pins []khrespins.Pin) error {
	newest := ""

	for i := range pins {
		if pins[i].Setter != compat.Repo+".git" {
			continue
		}

		tag := pins[i].Tag()
		if !semver.IsValid(tag) {
			return fmt.Errorf("%s: %s pins %q, not a Talos release", pins[i].File, pins[i].Key, tag)
		}

		if newest == "" || semver.Compare(tag, newest) > 0 {
			newest = tag
		}
	}

	if newest == "" {
		return fmt.Errorf("no pin names %s.git, the Talos release the clusters run", compat.Repo)
	}

	var errs []error

	for i := range pins {
		p := &pins[i]
		if p.Setter != talosImage && !strings.HasPrefix(p.Setter, compat.Repo+"/releases/") {
			continue
		}

		if tag := p.Tag(); tag != newest {
			errs = append(errs, fmt.Errorf("%s: %s pins Talos %s, not %s, the newest the clusters pin",
				p.File, p.Key, tag, newest))
		}
	}

	return errors.Join(errs...)
}
