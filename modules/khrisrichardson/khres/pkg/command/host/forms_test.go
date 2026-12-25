// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package host_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/host"
)

// TestForms checks that a registered form gets the workspace and is released,
// with what fails said, and that one registered twice installs nothing.
func TestForms(t *testing.T) {
	const once, twice, file = "once", "twice", "a.txt"

	register := func(name string, fails error) {
		host.RegisterForm(name, func(workspace tree.Tree) (host.Form, func() error) {
			return func(ctx context.Context, _ *command.Tool) (*host.Install, error) {
				key, err := workspace.Contents(ctx, file)

				return &host.Install{Key: key}, err
			}, func() error { return fails }
		})
	}

	register(once, errors.New("not released"))
	register(twice, nil)
	register(twice, nil)

	forms, release := host.Forms(tree.Files{file: "the workspace's"})

	got, err := forms[once](t.Context(), nil)
	if err != nil || got.Key != "the workspace's" {
		t.Errorf("the form read %v, %v; want the workspace's file", got, err)
	}

	if _, err := forms[twice](t.Context(), nil); err == nil ||
		!strings.Contains(err.Error(), "two packages") {
		t.Errorf("a form registered twice: got %v, want an error", err)
	}

	if err := release(); err == nil || !strings.Contains(err.Error(), "not released") {
		t.Errorf("release = %v, want what failed", err)
	}
}
