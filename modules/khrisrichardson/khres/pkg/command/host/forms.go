// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package host

import (
	"context"
	"errors"
	"fmt"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// NewForm returns an install form that reads the pins of workspace, and what
// releases what the form keeps between tools, which the caller calls once it
// installs no more.
type NewForm func(workspace tree.Tree) (form Form, release func() error)

// newForm is an install form by its name in a record.
type newForm struct {
	name string
	of   NewForm
}

// newForms are what RegisterForm registers.
var newForms []newForm

// RegisterForm registers the install form that a record names name, such as
// cli.InstallWolfi, so what installs tools names no package that knows one. The
// package that knows it calls this in its init.
func RegisterForm(name string, of NewForm) {
	newForms = append(newForms, newForm{name: name, of: of})
}

// Forms returns each registered install form for the tools of workspace, for
// Installer.Forms, and what releases them all. A form that two packages register
// installs nothing, since what they install could differ.
func Forms(workspace tree.Tree) (forms map[string]Form, release func() error) {
	forms = map[string]Form{}
	releases := make([]func() error, 0, len(newForms))

	for _, n := range newForms {
		if _, ok := forms[n.name]; ok {
			forms[n.name] = func(context.Context, *command.Tool) (*Install, error) {
				return nil, fmt.Errorf("two packages register the install form %s", n.name)
			}

			continue
		}

		form, done := n.of(workspace)
		forms[n.name] = form

		releases = append(releases, done)
	}

	return forms, func() error {
		errs := make([]error, 0, len(releases))
		for _, done := range releases {
			errs = append(errs, done())
		}

		return errors.Join(errs...)
	}
}
