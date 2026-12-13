// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubDataCollector is a simple DataCollector for the FetchAll tests.
type stubDataCollector struct {
	defaultErr error
	collectErr error
	collected  bool
}

func (s *stubDataCollector) Default() error { return s.defaultErr }
func (s *stubDataCollector) CollectData(_ context.Context) error {
	s.collected = true

	return s.collectErr
}

func TestFetchAll_AllSucceed(t *testing.T) {
	c1 := &stubDataCollector{}
	c2 := &stubDataCollector{}

	err := FetchAll(context.Background(), []DataCollector{c1, c2})

	require.NoError(t, err)
	assert.True(t, c1.collected)
	assert.True(t, c2.collected)
}

func TestFetchAll_DefaultFails_PropagatesError(t *testing.T) {
	failing := &stubDataCollector{defaultErr: errors.New("defaulting failed")}
	ok := &stubDataCollector{}

	err := FetchAll(context.Background(), []DataCollector{failing, ok})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "defaulting failed")
}

func TestFetchAll_CollectFails_PropagatesError(t *testing.T) {
	failing := &stubDataCollector{collectErr: errors.New("collect failed")}

	err := FetchAll(context.Background(), []DataCollector{failing})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "collect failed")
}
