// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package skip

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
)

// The tests' two modules, their functions, and the action most skips name.
const (
	tool        = "tool"
	server      = "mod"
	clusters    = "clusters"
	render      = "render"
	serve       = "server"
	clustersDoc = "Clusters fails when a cluster breaks."
	renderDoc   = "Render writes."
	serveDoc    = "Server serves."
	check       = "check"
)

// functions are the main-object functions of the tests' two modules.
var functions = map[string]map[string]string{
	tool:   {clusters: clustersDoc, render: renderDoc},
	server: {serve: serveDoc},
}

func TestResolve(t *testing.T) {
	got, err := resolve([]toml.Skip{
		{Module: tool, Action: "generate", Pattern: render},
		{Module: server, Action: "up", Pattern: serve},
		{Module: tool, Action: check, Pattern: clusters},
		{Module: tool, Action: check, Pattern: render + ":stale"},
	}, functions)

	want := []Function{
		{Module: server, Name: serve, Action: "up", Description: serveDoc},
		{Module: tool, Name: clusters, Action: check, Description: clustersDoc},
		{Module: tool, Name: render + "/stale", Action: check, Description: renderDoc},
		{Module: tool, Name: render, Action: "generate", Description: renderDoc},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("resolve = %v, %v, want %v", got, err, want)
	}
}

// TestResolveRefuses is the control: a skip that removes nothing fails.
func TestResolveRefuses(t *testing.T) {
	for name, s := range map[string]toml.Skip{
		"a missing function": {Module: tool, Action: check, Pattern: "boot"},
		"a glob":             {Module: tool, Action: check, Pattern: "*"},
		"a path below none":  {Module: tool, Action: check, Pattern: "boot/stale"},
		"a glob below one":   {Module: tool, Action: check, Pattern: render + "/*"},
		"an unknown module":  {Module: "gone", Action: check, Pattern: clusters},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := resolve([]toml.Skip{s}, functions)

			want := "modules." + s.Module + "." + s.Action + `.skip names "` + s.Pattern + `"`
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("resolve = %v, want an error containing %q", err, want)
			}

			unnamed, ok := errors.AsType[*UnnamedError](err)
			if !ok || len(unnamed.Skips) != 1 || unnamed.Skips[0] != s {
				t.Errorf("resolve = %v, want an *UnnamedError naming %v", err, s)
			}
		})
	}
}
