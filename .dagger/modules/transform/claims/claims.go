// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package claims finds the KRM functions that move the workspace's pins: those
// that claim a setter, as each function says itself. The Pins generator runs
// them, and the docs' tables name each beside the pins it moves.
package claims

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

// Function is a KRM function that says which setters it pins.
type Function interface {
	// Name returns the function's name, for an error to say.
	Name(ctx context.Context) (string, error)
	// Claims returns those of setters the function pins.
	Claims(ctx context.Context, setters []string) ([]string, error)
}

// Claimable returns the setters of pins that a pin transformer may claim,
// sorted, once each: every one but those derived from a file of the workspace.
func Claimable(pins []khrespins.Pin) []string {
	var setters []string

	for i := range pins {
		if _, ok := khrespins.SetterFile(pins[i].Setter); !ok {
			setters = append(setters, pins[i].Setter)
		}
	}

	slices.Sort(setters)

	return slices.Compact(setters)
}

// Set returns those of functions that move pins, in their order: each
// whose Claims over setters is not empty. A function that does not answer
// --claims, such as the kustomize formatter, claims none, so it is left out.
func Set[F Function](ctx context.Context, functions []F, setters []string) ([]F, error) {
	claimed, err := Of(ctx, functions, setters)
	if err != nil {
		return nil, err
	}

	moving := Moving(claimed)
	out := make([]F, len(moving))

	for k, i := range moving {
		out[k] = functions[i]
	}

	return out, nil
}

// Of returns what each of functions claims of setters, as its Claims says,
// asking them all at once.
func Of[F Function](ctx context.Context, functions []F, setters []string) ([][]string, error) {
	claimed := make([][]string, len(functions))
	errs := make([]error, len(functions))

	var wg sync.WaitGroup

	for i, f := range functions {
		wg.Go(func() {
			if claimed[i], errs[i] = f.Claims(ctx, setters); errs[i] != nil {
				name, _ := f.Name(ctx)
				errs[i] = fmt.Errorf("ask %s which setters it pins: %w", name, errs[i])
			}
		})
	}

	wg.Wait()

	return claimed, errors.Join(errs...)
}

// Moving returns the indexes, in order, of the functions that move pins,
// given what each claims: those that claim any setter.
func Moving(claimed [][]string) []int {
	var out []int

	for i, c := range claimed {
		if len(c) > 0 {
			out = append(out, i)
		}
	}

	return out
}
