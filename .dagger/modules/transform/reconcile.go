// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/reconcile"

	"dagger/transform/internal/dagger"
)

// Reconcile returns the change that brings every generated file up to date
// with the checkout's uncommitted changes, or with what changed since base.
//
// The changes wake each generator that reads what they change, or whose code
// they change, and what those write wakes the next, until no generator changes
// anything. A generator that writes what another reads, or is built from, runs
// before it. With all, every generator runs, as after a change to everything.
// With network, so do those whose output changes with nothing here changing,
// such as the pins, whose sources publish new versions. With reverse, every
// tie of the order goes the other way. It logs each generator it runs, what it
// did and how long it took.
func (*Transform) Reconcile(
	ctx context.Context,
	ws *dagger.Workspace,
	// A commit of the checkout's history, such as a pull request's base, to
	// start from what changed since, not the uncommitted changes.
	// +optional
	base string,
	// Run every generator, not only those the changes reach.
	// +optional
	all bool,
	// Run the generators whose output changes with no change here, too.
	// +optional
	network bool,
	// Break every tie of the order the other way.
	// +optional
	reverse bool,
) (*dagger.Changeset, error) {
	start := ws.Git().Uncommitted()
	if base != "" {
		start = reconcile.Since(ws, base)
	}
	return reconcile.Reconcile(ctx, ws, start, reconcile.Options{
		All: all, Network: network, Reverse: reverse, Log: os.Stderr,
	})
}

// Reconciled fails when Reconcile, with the same arguments, would change
// anything: when a generated file is not what its generator writes from the
// workspace. The error holds the change, as a patch.
func (t *Transform) Reconciled(
	ctx context.Context,
	ws *dagger.Workspace,
	// A commit of the checkout's history, such as a pull request's base, to
	// start from what changed since, not the uncommitted changes.
	// +optional
	base string,
	// Run every generator, not only those the changes reach.
	// +optional
	all bool,
	// Break every tie of the order the other way.
	// +optional
	reverse bool,
) error {
	change, err := t.Reconcile(ctx, ws, base, all, false, reverse)
	if err != nil {
		return err
	}
	empty, err := change.IsEmpty(ctx)
	if err != nil || empty {
		return err
	}
	patch, err := change.AsPatch().Contents(ctx)
	if err != nil {
		return err
	}
	return errors.New("these generated files are not what their generators write; " +
		"run dagger call transform reconcile -y:\n" + patch)
}

// Plan returns, as JSON, the checks that what changed since base reaches, by
// module: an array of objects, each a module and the names of its checks, in
// the module's order. A change reaches a check as it wakes a generator:
// through what the check declares it reads, or the files it is built from.
// With no base, it returns every check.
func (*Transform) Plan(
	ctx context.Context,
	ws *dagger.Workspace,
	// A commit of the checkout's history, such as a pull request's base.
	// +optional
	base string,
) (string, error) {
	var change *dagger.Changeset
	if base != "" {
		change = reconcile.Since(ws, base)
	}
	names, err := reconcile.Checks(ctx, ws, change, base == "")
	if err != nil {
		return "", err
	}
	type module struct {
		Module string   `json:"module"`
		Checks []string `json:"checks"`
	}
	out := []module{}
	for _, name := range names {
		m, _, _ := strings.Cut(name, "/")
		if len(out) == 0 || out[len(out)-1].Module != m {
			out = append(out, module{Module: m})
		}
		out[len(out)-1].Checks = append(out[len(out)-1].Checks, name)
	}
	b, err := json.Marshal(out)
	return string(b), err
}
