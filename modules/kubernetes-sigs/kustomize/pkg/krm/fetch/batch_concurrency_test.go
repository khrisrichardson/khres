// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fetch_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/fetch"
)

// slowCollector waits for a context cancellation or a timer.
type slowCollector struct {
	duration time.Duration
	canceled bool
}

func (*slowCollector) Default() error { return nil }
func (s *slowCollector) CollectData(ctx context.Context) error {
	select {
	case <-time.After(s.duration):
		return nil
	case <-ctx.Done():
		s.canceled = true

		return ctx.Err()
	}
}

func TestFetchAll_ContextTimeout(t *testing.T) {
	// A context that times out long before the collector would finish: a
	// collector that could finish within a scheduling delay of the deadline
	// would race it, and select picks either when both are ready.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	slow := &slowCollector{duration: time.Hour}
	err := fetch.All(ctx, []fetch.DataCollector{slow})

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.True(t, slow.canceled, "slow collector should have been canceled by timeout")
}

func TestFetchAll_FailFast(t *testing.T) {
	ctx := context.Background()

	failing := &stubDataCollector{collectErr: errors.New("immediate failure")}
	slow := &slowCollector{duration: 1 * time.Second}

	start := time.Now()
	err := fetch.All(ctx, []fetch.DataCollector{failing, slow})

	// The call should return almost immediately because the first one failed
	require.Error(t, err)
	assert.Contains(t, err.Error(), "immediate failure")
	assert.Less(t, time.Since(start), 100*time.Millisecond, "All should fail fast")
	assert.True(t, slow.canceled, "slow collector should have been canceled when peer failed")
}
