// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/secret"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/login"
)

// registryLogins are the logins of a Docker configuration that was given as a secret.
type registryLogins struct {
	*login.Logins

	// id is the secret's, which says nothing of what it holds.
	id string
}

// logins returns the logins p was given, and nil when it was given none.
func (p *Pins) logins(ctx context.Context) (*registryLogins, error) {
	if p.DockerConfig == nil {
		return nil, nil //nolint:nilnil // no logins are no fault, and nil logs in nowhere
	}

	contents, err := p.DockerConfig.Plaintext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the Docker configuration: %w", err)
	}

	id, err := p.DockerConfig.ID(ctx)
	if err != nil {
		return nil, fmt.Errorf("identify the Docker configuration: %w", err)
	}

	logins, err := login.Parse(contents)
	if err != nil {
		return nil, err
	}

	return &registryLogins{Logins: logins, id: string(id)}, nil
}

// of returns the login to registry, and whether there is one.
func (l *registryLogins) of(
	registry string,
) (username string, password *core.Secret, ok bool, err error) {
	if l == nil {
		return "", nil, false, nil
	}

	username, plaintext, ok, err := l.Of(registry)
	if err != nil || !ok {
		return "", nil, false, err
	}

	return username, secret.New("registry-login", []byte(l.id+"\n"+registry), plaintext), true, nil
}

// with returns a context whose calls to registries log in with l.
func (l *registryLogins) with(ctx context.Context) context.Context {
	if l == nil {
		return ctx
	}

	return login.With(ctx, l.Logins)
}
