// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package providertest provides test doubles for the provider package.
package providertest

import (
	"context"
	"fmt"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/stretchr/testify/mock"

	"github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
)

// MockLister is a testify mock of Lister for tests that must not touch the network.
type MockLister struct {
	mock.Mock
}

// List returns the references and error configured on the mock.
func (m *MockLister) List(
	ctx context.Context, g *v1alpha1.GitRepository,
) ([]*plumbing.Reference, error) {
	args := m.Called(ctx, g)

	var rfs []*plumbing.Reference

	if args.Get(0) != nil {
		var ok bool

		rfs, ok = args.Get(0).([]*plumbing.Reference)
		if !ok {
			panic(fmt.Sprintf("MockLister: unexpected return type %T", args.Get(0)))
		}
	}

	return rfs, args.Error(1)
}

// NewRef returns a hash reference with the given full reference name and hash.
func NewRef(name, hash string) *plumbing.Reference {
	return plumbing.NewHashReference(
		plumbing.ReferenceName(name),
		plumbing.NewHash(hash),
	)
}
