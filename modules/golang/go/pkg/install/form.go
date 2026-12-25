// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package install

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/host"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"
)

//nolint:gochecknoinits // an owner registers its form in init, as a database/sql driver does
func init() {
	host.RegisterForm(cli.InstallSource, func(workspace tree.Tree) (host.Form, func() error) {
		w := &workspaceGo{workspace: workspace}

		return w.form, w.close
	})
}

// workspaceGo is the Go a workspace pins, which it finds for the first tool that
// needs it: one it builds, or Go itself.
type workspaceGo struct {
	workspace tree.Tree

	mu   sync.Mutex
	held *Locked
	// module is the directory of the module that pins it, once it is found.
	module string
}

// form is a host.Form.
func (w *workspaceGo) form(ctx context.Context, tool *command.Tool) (*host.Install, error) {
	held, err := w.find(ctx)
	if err != nil {
		return nil, err
	}

	s := Source{Workspace: w.workspace, Toolchain: held.Toolchain()}

	return s.Form(ctx, tool)
}

// find returns the Go that w's workspace pins.
func (w *workspaceGo) find(ctx context.Context) (*Locked, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.held != nil {
		return w.held, nil
	}

	module, err := goModule(ctx, w.workspace)
	if err != nil {
		return nil, err
	}

	held, err := LockedGo(ctx, w.workspace, nil, module)
	if err != nil {
		return nil, err
	}

	w.held, w.module = held, module

	return held, nil
}

// close removes the Go, when one was found.
func (w *workspaceGo) close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.held == nil {
		return nil
	}

	return w.held.Close()
}

// goModule returns the directory of the one module of workspace that pins
// Wolfi's Go. It fails when none does, or several, which could pin two.
func goModule(ctx context.Context, workspace tree.Tree) (string, error) {
	pins, err := khrespins.Read(ctx, workspace)
	if err != nil {
		return "", fmt.Errorf("find the Go to build with: %w", err)
	}

	var found []string

	for i := range pins {
		p := &pins[i]
		if path.Base(p.File) != khrespins.EnvFile || !wolfios.IsSetter(p.Setter) {
			continue
		}

		name, err := wolfios.Package(p.Setter)
		if err != nil {
			return "", fmt.Errorf("%s: %w", p.File, err)
		}

		if isGo(name) {
			found = append(found, path.Dir(p.File))
		}
	}

	switch len(found) {
	case 0:
		return "", errors.New("no module pins Wolfi's Go")
	case 1:
		return found[0], nil
	}

	return "", fmt.Errorf("modules that pin Wolfi's Go: %s: want one", strings.Join(found, " and "))
}
