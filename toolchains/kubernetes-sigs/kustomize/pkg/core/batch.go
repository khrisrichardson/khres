// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package core collects what KRM functions read concurrently, over HTTP reads
// that retry with backoff.
package core

import (
	"context"
	"fmt"

	"golang.org/x/sync/errgroup"
	"k8s.io/klog/v2"
)

// DataCollector is implemented by objects that apply defaults and then fetch their own remote
// data.
type DataCollector interface {
	Default() error
	CollectData(ctx context.Context) error
}

// FetchAll defaults and collects every collector concurrently, returning the first error.
func FetchAll(ctx context.Context, collectors []DataCollector) error {
	g, ctx := errgroup.WithContext(ctx)

	for _, c := range collectors {
		g.Go(func() error {
			klog.V(2).InfoS("fetching remote data", "collector", fmt.Sprintf("%T", c))

			if err := c.Default(); err != nil {
				return err
			}

			return c.CollectData(ctx)
		})
	}

	return g.Wait()
}
