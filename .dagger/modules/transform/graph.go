// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	daggertoml "github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/dagger/toml"
	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
)

// dependenciesName is the name of the graph of the projects' dependencies.
const dependenciesName = "dependencies"

// nodeID matches what a Mermaid node ID cannot hold.
var nodeID = regexp.MustCompile(`[^A-Za-z0-9]`)

// projectEdge is one project calling another's module: from builds on to.
type projectEdge struct {
	from, to string
}

// dependencyGraph returns a Mermaid flowchart of the projects under
// toolchains/, with an arrow from each to every project whose module one of
// its modules calls, as the clients dagger.toml records say. dagger-generate/config
// writes those from the code's imports, so the graph is the code's.
func (t *tables) dependencyGraph(ctx context.Context) (string, error) {
	contents, err := t.source.File("dagger.toml").Contents(ctx)
	if err != nil {
		return "", err
	}

	edges, err := projectEdges(contents)
	if err != nil {
		return "", err
	}

	return mermaid(edges), nil
}

// projectEdges returns the dependencies between the projects under toolchains/
// that the clients of config, a dagger.toml, record, sorted and each once.
func projectEdges(config string) ([]projectEdge, error) {
	clients, err := daggertoml.Clients(config)
	if err != nil {
		return nil, err
	}

	var edges []projectEdge

	for scope, cs := range clients {
		from, ok := workspace.Project(scope)
		if !ok {
			continue
		}

		for _, c := range cs {
			to, ok := workspace.Project(c)

			e := projectEdge{from, to}
			if ok && from != to && !slices.Contains(edges, e) {
				edges = append(edges, e)
			}
		}
	}

	slices.SortFunc(edges, func(a, b projectEdge) int {
		return strings.Compare(a.from+" "+a.to, b.from+" "+b.to)
	})

	return edges, nil
}

// mermaid returns edges as a Mermaid flowchart in a fenced code block, which
// GitHub draws.
func mermaid(edges []projectEdge) string {
	var b strings.Builder
	b.WriteString("```mermaid\nflowchart LR\n")

	for _, e := range edges {
		fmt.Fprintf(&b, "  %s[%s] --> %s[%s]\n", node(e.from), e.from, node(e.to), e.to)
	}

	b.WriteString("```\n")

	return b.String()
}

// node returns the Mermaid node ID of project.
func node(project string) string {
	return nodeID.ReplaceAllString(project, "_")
}

// edgeCount returns the number of arrows of a Mermaid flowchart.
func edgeCount(graph string) int {
	return strings.Count(graph, " --> ")
}
