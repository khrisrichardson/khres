// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outside

import (
	_ "embed"

	"golang.org/x/tools/txtar"
)

// outdated is a repository's files, in one, since Go embeds no directory with a go.mod.
//
//go:embed outdated.txtar
var outdated []byte

// Outdated returns the files of a repository that are out of date in every way that a
// generator repairs, so that each generator has something to change.
func Outdated() []txtar.File { return txtar.Parse(outdated).Files }

const (
	// aRender is what a generator needs that works on what transformers render.
	aRender = "a kustomization that this repository's transformers render"
	// aSetting is what one needs that works on what the workspace's dagger.toml says.
	aSetting = "a setting of its module"
)

// needsMore has the generators that can't change anything in Outdated, each by its module's
// name and its own, with what they would need there.
var needsMore = map[string]string{
	"importvet-transform rules":           aRender,
	"kustomize-transform examples":        aRender,
	"pins server-versions":                aSetting,
	"talos-transform built-elsewhere":     aRender,
	"talos-transform kubernetes":          aRender,
	"talos-transform kubernetes-versions": aRender,
	"talos-transform port":                aRender,
	"talos-transform render":              aRender,
	"talos-transform schematic":           aRender,
}
