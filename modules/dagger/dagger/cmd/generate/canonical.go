// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// table is one table of a TOML file: its key, as its header names it, and its
// text, as the file writes it, from its header's line up to the next header's.
type table struct {
	// key is the table's key, its parts unquoted; nil for the text before the
	// first header.
	key []string
	// text is the table's text, comments and all.
	text string
}

// tables splits contents into its tables, where the TOML parser finds their
// headers; text before the first header is a table with no key. It fails on
// contents that do not parse.
func tables(contents string) ([]table, error) {
	var p unstable.Parser
	p.Reset([]byte(contents))

	var (
		heads  []table
		starts []int
	)

	for p.NextExpression() {
		e := p.Expression()
		if e.Kind != unstable.Table && e.Kind != unstable.ArrayTable {
			continue
		}

		var key []string
		for it := e.Key(); it.Next(); {
			if key == nil {
				// A header starts its line, so the table starts there.
				offset := int(it.Node().Raw.Offset)
				starts = append(starts, strings.LastIndex(contents[:offset], "\n")+1)
			}

			key = append(key, string(it.Node().Data))
		}

		heads = append(heads, table{key: key})
	}

	if err := p.Error(); err != nil {
		return nil, fmt.Errorf("parse dagger.toml: %w", err)
	}

	starts = append(starts, len(contents))

	var out []table
	if starts[0] > 0 {
		out = append(out, table{text: contents[:starts[0]]})
	}

	for i, t := range heads {
		t.text = contents[starts[i]:starts[i+1]]
		out = append(out, t)
	}

	return out, nil
}

// modulesTable is the key of dagger.toml's table of the modules it installs,
// [modules], whose subtables are each one module's.
//
//nolint:layout // "modules" is a key of dagger.toml here, not the repository's modules/ directory.
const modulesTable = "modules"

// moduleOf returns the module a table belongs to: its name, and whether the
// table is the module's own, [modules.<name>], rather than one of its tables.
// It is false for a table of no module.
func moduleOf(t table) (name string, own, ok bool) {
	if len(t.key) < 2 || t.key[0] != modulesTable {
		return "", false, false
	}

	return t.key[1], len(t.key) == 2, true
}

// scopeOf returns the directory of the module whose Go SDK scope t is,
// [sdks.go.scopes."<dir>"], and false for any other table.
func scopeOf(t table) (string, bool) {
	if len(t.key) != 4 || !slices.Equal(t.key[:3], []string{"sdks", "go", "scopes"}) {
		return "", false
	}

	return t.key[3], true
}

// ownedScope reads a scope table that Config owns whole: one holding only
// is-module = true, its name and its clients, with no comment. It is false for
// any other, which Config leaves as written.
func ownedScope(t table) (dir, name string, clients []string, ok bool) {
	dir, ok = scopeOf(t)
	if !ok || strings.Contains(t.text, "#") {
		return "", "", nil, false
	}

	var s struct {
		SDKs struct {
			Go struct {
				Scopes map[string]map[string]any `toml:"scopes"`
			} `toml:"go"`
		} `toml:"sdks"`
	}
	// Lenient: Dagger owns dagger.toml's keys, and this reads only the few it needs.
	if toml.Unmarshal([]byte(t.text), &s) != nil {
		return "", "", nil, false
	}

	body := s.SDKs.Go.Scopes[dir]
	isModule, _ := body["is-module"].(bool)

	name, _ = body["name"].(string)
	if !isModule || name == "" {
		return "", "", nil, false
	}

	for k := range maps.Keys(body) {
		if k != "is-module" && k != "name" && k != "clients" {
			return "", "", nil, false
		}
	}

	list, _ := body["clients"].([]any)
	for _, c := range list {
		client, isString := c.(string)
		if !isString {
			return "", "", nil, false
		}

		clients = append(clients, path.Clean(client))
	}

	return dir, name, clients, true
}

// sources returns the directory of each module of the workspace ts declares,
// by its name.
func sources(ts []table) map[string]string {
	out := map[string]string{}

	for _, t := range ts {
		if _, own, ok := moduleOf(t); ok && own {
			// A table that does not parse is left as written.
			dirs, _ := daggertoml.Modules(t.text)
			maps.Copy(out, dirs)
		}
	}

	return out
}

// splitScopes returns each scope Config owns in ts, keyed by its module's
// directory, and the tables of ts that are not one, in their order. A scope
// whose clients are sorted keeps its text, whose layout is the workspace's
// TOML formatter's; another is written as scope writes it. A scope whose
// directory is not in hasModule stays with the kept tables.
func splitScopes(ts []table, hasModule map[string]bool) (scopes map[string]string, kept []table) {
	scopes = map[string]string{}

	for _, t := range ts {
		if dir, name, clients, ok := ownedScope(t); ok && hasModule[dir] {
			scopes[dir] = strings.TrimRight(t.text, "\n") + "\n"
			if !slices.IsSorted(clients) {
				scopes[dir] = scope(dir, name, clients)
			}

			continue
		}

		kept = append(kept, t)
	}

	return scopes, kept
}

// canonical returns contents, a dagger.toml, with each scope Config owns, its
// clients sorted, right after its module's tables, so the file reads the same
// however its scopes were added. Every other table is
// copied as it is, in its place.
func canonical(contents string) (string, error) {
	ts, err := tables(contents)
	if err != nil {
		return "", err
	}

	srcs := sources(ts)

	hasModule := map[string]bool{}
	for _, src := range srcs {
		hasModule[src] = true
	}

	scopes, kept := splitScopes(ts, hasModule)

	var b strings.Builder

	pending := ""
	flush := func(last bool) {
		if pending == "" {
			return
		}

		if !strings.HasSuffix(b.String(), "\n\n") {
			b.WriteString("\n")
		}

		b.WriteString(scopes[pending])

		if !last {
			b.WriteString("\n")
		}

		pending = ""
	}

	for _, t := range kept {
		name, own, ok := moduleOf(t)
		// A scope follows its module's last table.
		if !ok || own || srcs[name] != pending {
			flush(false)
		}

		b.WriteString(t.text)

		if _, has := scopes[srcs[name]]; ok && own && has {
			pending = srcs[name]
		}
	}

	flush(true)

	return b.String(), nil
}
