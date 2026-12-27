// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package moves

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// Rejection is a setter whose value its signature rule rejects, and why.
type Rejection struct {
	Setter, Reason string
}

// heldPin is a moved setter that hold took back, at its old value, with the
// value it was moving to and why its signature rule rejects that.
type heldPin struct {
	Setter, At, Rejected, Reason string
}

// holds is what hold did.
type holds[T tree.Tree] struct {
	// out is the tree with the pins it held back at their old values.
	out T
	// held are those pins, and why each was held.
	held []heldPin
	// was and now are the value of each setter before and after the pin
	// transformers ran.
	was, now map[string]string
}

// hold returns pinned, source after the pin transformers ran, with each setter
// they moved to an image or a GitHub release asset its signature rule rejects
// back at its value in source, and the setters that say more of the same pin,
// such as its digest or its asset's name, with it. The next run asks again, so a
// pin moves once its release passes.
func hold[T tree.Tree](ctx context.Context, host Host[T], source, pinned T) (*holds[T], error) {
	before, err := khrespins.Read(ctx, source)
	if err != nil {
		return nil, err
	}

	after, err := khrespins.Read(ctx, pinned)
	if err != nil {
		return nil, err
	}

	h := &holds[T]{out: pinned, was: bySetter(before), now: bySetter(after)}

	moved := movedSetters(h.was, h.now)
	if len(moved) == 0 {
		return h, nil
	}

	rejected, err := host.Rejected(ctx, pinned, moved)
	if err != nil {
		return nil, fmt.Errorf("verify the moved pins: %w", err)
	}

	values := map[string]string{}

	for _, r := range rejected {
		for s, v := range h.was {
			if samePin(r.Setter, s) {
				values[s] = v
			}
		}

		h.held = append(h.held, heldPin{
			Setter: r.Setter, At: h.was[r.Setter], Rejected: h.now[r.Setter], Reason: r.Reason,
		})
	}

	edits, err := writeSetters(ctx, pinned, after, values)
	if err != nil {
		return nil, err
	}

	h.out, err = edited(ctx, host, pinned, edits)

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

// writeSetters returns the edits that write each setter of values as it says, in
// each file of pins that names one, as source has the file.
func writeSetters(
	ctx context.Context, source tree.Tree, pins []khrespins.Pin, values map[string]string,
) (tree.Edits, error) {
	var files []string
	for i := range pins {
		if _, ok := values[pins[i].Setter]; ok && !slices.Contains(files, pins[i].File) {
			files = append(files, pins[i].File)
		}
	}

	edits := make(tree.Edits, 0, len(files))

	for _, f := range files {
		contents, err := source.Contents(ctx, f)
		if err != nil {
			return nil, err
		}

		written, _, err := setters.Default.Write(contents, values)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}

		edits = append(edits, tree.Write(f, written))
	}

	return edits, nil
}
