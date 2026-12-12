// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg/setters"

	"dagger/transform/internal/dagger"
	cosignvalidate "dagger/transform/internal/dagger/clients/cosign-validate"
)

// heldPrefix starts each line hold returns, which the upgrade's pull request
// lists.
const heldPrefix = "held "

// hold returns pinned, source after the pin transformers ran, with each setter
// they moved to an image or a GitHub release asset its signature rule rejects
// back at its value in source, and the setters that say more of the same pin,
// such as its digest or its asset's name, with it; and, for each it held, a
// line saying why. The next run asks again, so a pin moves once its release
// passes.
func hold(
	ctx context.Context, source, pinned *dagger.Directory,
) (held *dagger.Directory, lines []string, err error) {
	before, err := workspace.Pins(ctx, source)
	if err != nil {
		return nil, nil, err
	}
	after, err := workspace.Pins(ctx, pinned)
	if err != nil {
		return nil, nil, err
	}
	was := bySetter(before)
	moved := movedSetters(was, bySetter(after))
	if len(moved) == 0 {
		return pinned, nil, nil
	}
	rejected, err := cosignvalidate.New().Unverified(ctx, pinned, moved)
	if err != nil {
		return nil, nil, fmt.Errorf("verify the moved pins: %w", err)
	}
	values := map[string]string{}
	for i := range rejected {
		var setter, reason string
		if setter, err = rejected[i].Setter(ctx); err != nil {
			return nil, nil, err
		}
		if reason, err = rejected[i].Reason(ctx); err != nil {
			return nil, nil, err
		}
		for s, v := range was {
			if samePin(setter, s) {
				values[s] = v
			}
		}
		lines = append(lines, fmt.Sprintf("%s%s at %s: %s", heldPrefix, setter, was[setter], reason))
	}
	held, err = writeSetters(ctx, pinned, after, values)
	return held, lines, err
}

// bySetter returns the value each setter of pins writes.
func bySetter(pins []workspace.Pin) map[string]string {
	out := make(map[string]string, len(pins))
	for i := range pins {
		out[pins[i].Setter] = pins[i].Pinned()
	}
	return out
}

// movedSetters returns, sorted, the setters of was whose values now changes.
func movedSetters(was, now map[string]string) []string {
	var moved []string
	for _, s := range slices.Sorted(maps.Keys(now)) {
		if old, ok := was[s]; ok && old != now[s] {
			moved = append(moved, s)
		}
	}
	return moved
}

// samePin reports whether setter s says more of the pin setter names: it is
// setter, or setter with a suffix, such as @digest or ?asset.
func samePin(setter, s string) bool {
	return s == setter || strings.HasPrefix(s, setter+"@") || strings.HasPrefix(s, setter+"?")
}

// writeSetters returns dir with each setter of values written as it says, in
// each file of pins that names one.
func writeSetters(
	ctx context.Context, dir *dagger.Directory, pins []workspace.Pin, values map[string]string,
) (*dagger.Directory, error) {
	var files []string
	for i := range pins {
		if _, ok := values[pins[i].Setter]; ok && !slices.Contains(files, pins[i].File) {
			files = append(files, pins[i].File)
		}
	}
	for _, f := range files {
		contents, err := dir.File(f).Contents(ctx)
		if err != nil {
			return nil, err
		}
		written, _, err := setters.Write(contents, values)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		dir = dir.WithNewFile(f, written)
	}
	return dir, nil
}
