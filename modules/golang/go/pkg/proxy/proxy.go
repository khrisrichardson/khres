// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package proxy reads where a workspace has the go command read modules, and which
// checksum database it checks them by, in place of Go's public hosts.
//
// The workspace's update policy says so, as Renovate's env option does, in the forms of the
// go command's own GOPROXY and GOSUMDB.
package proxy

import (
	"context"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// File is the file that says it, from a workspace's root. A generator that asks reads it.
const File = policy.File

// Hosts are what the go command asks. One that is empty is Go's own.
type Hosts struct {
	// Proxy is a value of GOPROXY.
	Proxy string
	// ChecksumDatabase is a value of GOSUMDB.
	ChecksumDatabase string
}

// Of returns what source's update policy has the go command ask.
func Of(ctx context.Context, source tree.Tree) (Hosts, error) {
	stated, err := policy.Stated(ctx, source)
	if err != nil {
		return Hosts{}, err
	}

	return Hosts{Proxy: stated.Env.GoProxy, ChecksumDatabase: stated.Env.GoSumDB}, nil
}
