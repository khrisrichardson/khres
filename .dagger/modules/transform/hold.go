// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"

	"dagger/transform/internal/dagger"
	cosignvalidate "dagger/transform/internal/dagger/clients/cosign-validate"
)

// holds is what holdPins did.
type holds struct {
	// out is the directory with the pins it held back at their old values.
	out *dagger.Directory
	// held are those pins, and why each was held.
	held []heldPin
	// was and now are the value of each setter before and after the pin
	// transformers ran.
	was, now map[string]string
}

// holdPins returns pinned, source after the pin transformers ran, with each
// setter they moved to an image or a GitHub release asset its signature rule
// rejects back at its value in source, and the setters that say more of the
// same pin, such as its digest or its asset's name, with it. The next run asks
// again, so a pin moves once its release passes.
func holdPins(
	ctx context.Context, source, pinned *dagger.Directory,
) (*holds, error) {
	before, err := khrespins.Read(ctx, directory.Tree{Directory: source})
	if err != nil {
		return nil, err
	}

	after, err := khrespins.Read(ctx, directory.Tree{Directory: pinned})
	if err != nil {
		return nil, err
	}

	h := &holds{out: pinned, was: bySetter(before), now: bySetter(after)}

	moved := movedSetters(h.was, h.now)
	if len(moved) == 0 {
		return h, nil
	}

	rejected, err := cosignvalidate.New().Unverified(ctx, pinned, moved)
	if err != nil {
		return nil, fmt.Errorf("verify the moved pins: %w", err)
	}

	values := map[string]string{}

	for i := range rejected {
		var setter, reason string
		if setter, err = rejected[i].Setter(ctx); err != nil {
			return nil, err
		}

		if reason, err = rejected[i].Reason(ctx); err != nil {
			return nil, err
		}

		for s, v := range h.was {
			if samePin(setter, s) {
				values[s] = v
			}
		}

		h.held = append(h.held, heldPin{
			Setter: setter, At: h.was[setter], Rejected: h.now[setter], Reason: reason,
		})
	}

	h.out, err = writeSetters(ctx, pinned, after, values)

	return h, err
}

// bySetter returns the value each setter of pins writes.
func bySetter(pins []khrespins.Pin) map[string]string {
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
	ctx context.Context, dir *dagger.Directory, pins []khrespins.Pin, values map[string]string,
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

		written, _, err := setters.Default.Write(contents, values)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}

		dir = dir.WithNewFile(f, written)
	}

	return dir, nil
}
