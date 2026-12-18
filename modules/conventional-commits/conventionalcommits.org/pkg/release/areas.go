// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release

import (
	"cmp"
	"path"
	"slices"
	"strings"
)

// The areas of the workspace a change can fall in, in the order the notes list
// them when two hold as many changes.
const (
	Toolchains      = "Toolchains and services"
	Libraries       = "Libraries"
	PinTransformers = "Pin transformers"
	Checks          = "Checks"
	Generators      = "Generators"
	Writers         = "Writers"
	CI              = "CI and releases"
	Clusters        = "Clusters"
	Docs            = "Docs"
	Workspace       = "Workspace"
)

// areas are the areas, in order.
var areas = []string{
	Toolchains, Libraries, PinTransformers, Checks, Generators, Writers,
	CI, Clusters, Docs, Workspace,
}

// kinds are the areas of a Dagger module of a project by the last word of its
// directory's name, where this repository keeps a project's checks, generators
// and writers: any other is a tool, a runtime or a service. The notes group by
// path, which a change gives, not by what each module declares.
var kinds = map[string]string{
	"validate":  Checks,
	"transform": Generators,
	"generate":  Writers,
}

// modulesDirectory is the directory that holds the workspace's projects, and
// the one under .dagger that holds the workspace's own modules.
const modulesDirectory = "modules"

// Layout is what a change's paths are read against to find its area.
type Layout struct {
	// PinTransformers are the toolchains, each as its <org>/<project>, whose
	// cmd/transform is a pin transformer, a KRM function, not a Dagger module.
	PinTransformers []string
}

// place is where one path lies: its area, and the toolchain or cluster it
// belongs to, as <org>/<project>, or "".
type place struct {
	area, project string
}

// placeOf returns where p lies.
func (l Layout) placeOf(p string) place {
	parts := strings.Split(p, "/")
	if path.Ext(p) == ".md" {
		if parts[0] == modulesDirectory && len(parts) > 3 {
			return place{Docs, parts[1] + "/" + parts[2]}
		}

		return place{Docs, ""}
	}

	switch parts[0] {
	case ".github":
		return place{CI, ""}
	case ".dagger":
		if len(parts) > 3 && parts[1] == modulesDirectory {
			if area, ok := kinds[lastWord(parts[2])]; ok {
				return place{area, ""}
			}
		}

		return place{Workspace, ""}
	case "clusters":
		if len(parts) > 2 {
			return place{Clusters, parts[1]}
		}

		return place{Clusters, ""}
	case "docs":
		return place{Docs, ""}
	case modulesDirectory:
		if len(parts) > 3 {
			return place{l.toolchainArea(parts[1]+"/"+parts[2], parts[3:]), parts[1] + "/" + parts[2]}
		}
	}

	return place{Workspace, ""}
}

// toolchainArea returns the area of the path rest within the toolchain
// project.
func (l Layout) toolchainArea(project string, rest []string) string {
	switch {
	case rest[0] == "api":
		return PinTransformers
	case rest[0] == "pkg":
		return Libraries
	case rest[0] == "cmd" && len(rest) > 2:
		if rest[1] == "transform" && slices.Contains(l.PinTransformers, project) {
			return PinTransformers
		}

		if area, ok := kinds[lastWord(rest[1])]; ok {
			return area
		}
	}

	return Toolchains
}

// lastWord returns the last word of a module's directory's name.
func lastWord(name string) string {
	return name[strings.LastIndex(name, "-")+1:]
}

// incidental reports whether p changes only because something else did, so
// that it says nothing of where a change lies while the change holds other
// paths: a test, a generated file, or a module's requirements.
func incidental(p string) bool {
	base := path.Base(p)

	return strings.HasSuffix(base, "_test.go") || strings.HasSuffix(base, ".gen.go") ||
		base == "go.mod" || base == "go.sum" || strings.Contains(p, "/internal/dagger/") ||
		strings.Contains(p, "/testdata/")
}

// Place returns the area of a change to paths, and the toolchain or cluster it
// changes, or "": where most of its paths lie, reading first the paths that are
// neither incidental nor docs, then the docs, then the rest. A change with no
// paths lies in the Workspace.
func (l Layout) Place(paths []string) (area, project string) {
	tiers := [3][]place{}

	for _, p := range paths {
		pl := l.placeOf(p)
		switch {
		case incidental(p):
			tiers[2] = append(tiers[2], pl)
		case pl.area == Docs:
			tiers[1] = append(tiers[1], pl)
		default:
			tiers[0] = append(tiers[0], pl)
		}
	}

	for _, places := range tiers {
		if len(places) == 0 {
			continue
		}

		area = most(places, func(pl place) string { return pl.area }, areas)

		var in []place

		for _, pl := range places {
			if pl.area == area && pl.project != "" {
				in = append(in, pl)
			}
		}

		return area, most(in, func(pl place) string { return pl.project }, nil)
	}

	return Workspace, ""
}

// most returns the value of key that most of places have, breaking a tie by
// its index in order and then by the value, or "" when places is empty.
func most(places []place, key func(place) string, order []string) string {
	counts := map[string]int{}
	for _, pl := range places {
		counts[key(pl)]++
	}

	best := ""
	for v, n := range counts {
		if best == "" || n > counts[best] ||
			n == counts[best] && rank(v, best, order) < 0 {
			best = v
		}
	}

	return best
}

// rank compares a and b by their index in order, then by themselves.
func rank(a, b string, order []string) int {
	return cmp.Or(cmp.Compare(slices.Index(order, a), slices.Index(order, b)), cmp.Compare(a, b))
}
