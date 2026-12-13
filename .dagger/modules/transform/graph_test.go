// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// An arrow joins two projects once, however many of their modules call each
// other; a module calling its own project's, and one outside toolchains/, add
// none.
func TestProjectEdges(t *testing.T) {
	const config = `
[sdks.go.scopes."toolchains/sigstore/cosign/cmd/cosign"]
clients = ["./toolchains/wolfi-dev/os/cmd/wolfi"]

[sdks.go.scopes."toolchains/sigstore/cosign/cmd/validate"]
clients = ["./toolchains/sigstore/cosign/cmd/cosign", "./toolchains/wolfi-dev/os/cmd/wolfi"]

[sdks.go.scopes.".dagger/modules/transform"]
clients = ["./toolchains/wolfi-dev/os/cmd/wolfi"]
`

	edges, err := projectEdges(config)
	if err != nil {
		t.Fatal(err)
	}

	want := []projectEdge{{"sigstore/cosign", "wolfi-dev/os"}}
	if !slices.Equal(edges, want) {
		t.Errorf("projectEdges() = %v, want %v", edges, want)
	}
}

func TestMermaid(t *testing.T) {
	got := mermaid([]projectEdge{{"sigstore/cosign", "wolfi-dev/os"}})

	want := "```mermaid\nflowchart LR\n" +
		"  sigstore_cosign[sigstore/cosign] --> wolfi_dev_os[wolfi-dev/os]\n```\n"
	if got != want {
		t.Errorf("mermaid() =\n%s\nwant\n%s", got, want)
	}

	if n := edgeCount(got); n != 1 {
		t.Errorf("edgeCount() = %d, want 1", n)
	}
}

// A transformer that runs after none starts from the workspace, and one none
// runs after ends in the changeset.
func TestOrder(t *testing.T) {
	got := order([]pinTransformer{
		{name: "git/git", pins: "Git tags"},
		{name: "npm/cli", after: []string{"git/git"}, pins: "npm packages"},
	})

	want := "```mermaid\nflowchart LR\n" +
		"    ws[(\"workspace\")]\n" +
		"    ws --> git_git\n" +
		"    subgraph pins[\"the pin transformers, in order\"]\n" +
		"        direction LR\n" +
		"        git_git[\"git/git<br/>Git tags\"]\n" +
		"        npm_cli[\"npm/cli<br/>npm packages\"]\n" +
		"        git_git --> npm_cli\n" +
		"    end\n" +
		"    npm_cli --> cs\n" +
		"    cs[\"one changeset\"] -->|dagger generate| ws\n" +
		"```\n"
	if got != want {
		t.Errorf("order() =\n%s\nwant\n%s", got, want)
	}
}
