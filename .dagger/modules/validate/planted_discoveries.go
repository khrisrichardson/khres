// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/validate/discoveries"
)

// discoveriesCheck is the check of each discovery registered, by DAG link.
const discoveriesCheck = "dag://#Validate.discoveries"

// brokenDiscovery is the stand-in of plantedDiscovery.
const brokenDiscovery = "planted:broken"

// plantedDiscovery returns a discovery of the text files that gives each by its path,
// which as a pattern may match another file, or none.
func plantedDiscovery() discovery.Discovery {
	texts := []string{"**/*.txt"}

	return discovery.Discovery{
		StandsIn: brokenDiscovery, From: texts,
		Find: func(ctx context.Context, source tree.Tree) ([]string, error) {
			return source.Matching(ctx, texts)
		},
	}
}

// discoveriesControls returns the controls of check, which judges what this module
// registers, on any files. No file makes a sound discovery break a rule, so one that
// breaks one is planted beside those.
func discoveriesControls(check workspaceCheck) []control.Control {
	const module, source = "module example.com/planted\n", "package planted\n"

	planted := core.NewDirectory().WithNewFile("[slug].txt", "").WithNewFile("other.bin", "")

	return []control.Control{
		{
			Check: discoveriesCheck, Input: "a discovery that gives a path for a pattern",
			Want: outcome.Findings, At: brokenDiscovery, Says: discoveries.Rule,
			Run: func(ctx context.Context) error {
				return judgeDiscoveries(ctx, planted,
					append(discovery.Registered(), plantedDiscovery()))
			},
		},
		{
			Check: discoveriesCheck, Input: "a Go module in a directory whose name is a pattern",
			Want: outcome.Clean, At: "go:modules",
			Run: check.on(map[string]string{
				"[slug]/go.mod": module, "[slug]/planted.go": source,
				"s/go.mod": module, "s/planted.go": source, "other.bin": "",
			}),
		},
		{
			Check: discoveriesCheck, Input: "a file that no discovery finds",
			Want: outcome.CouldNotRun, Says: "no discovery",
			Run: check.on(map[string]string{"other.bin": ""}),
		},
		{
			Check: discoveriesCheck, Input: "a go.mod that can't be read as one",
			Want: outcome.CouldNotRun, Says: "go.mod",
			Run: check.on(map[string]string{"go.mod": "module\n", "planted.go": source}),
		},
	}
}
