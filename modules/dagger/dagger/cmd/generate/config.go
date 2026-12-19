// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	daggertoml "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/toml"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/hold"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
	gomodule "github.com/khrisrichardson/khres/modules/golang/go/pkg/module"

	"dagger/dagger-generate/internal/dagger"
	"dagger/dagger-generate/internal/dagger/clients/taplo"
)

const (
	// moduleFile names the file that makes a directory a Dagger module, and names it.
	moduleFile = "dagger-module.toml"
	// clientsDir is where the Go SDK writes a module's generated clients.
	clientsDir = "internal/dagger/clients"
)

// clientImport matches the path of a generated client's import, capturing the
// importing module's name and the client's.
var clientImport = regexp.MustCompile(`^dagger/([a-z0-9-]+)/internal/dagger/clients/([a-z0-9-]+)$`)

// clientSearch finds the files that may import a generated client, whose
// import declarations are then read.
const clientSearch = `dagger/[a-z0-9-]+/internal/dagger/clients/`

// configFiles is what Config reads, the modules, the Go that imports their
// clients, and .gitattributes, which says which Go is generated, and writes:
// the source of each module and each scope in dagger.toml, which it lays out
// with taplo, and the client directories no recorded client generates, which
// it removes.
var configFiles = declaration.Files{
	Inputs: slices.Concat(declaration.ModuleFiles, []string{declaration.Attributes}),
	Outputs: []declaration.Output{
		{
			Kind: declaration.Shared, Paths: []string{declaration.Config},
			Part: declaration.TOMLKeys("modules.*.source", "sdks.go.scopes.*.*"),
		},
		{Kind: declaration.Shared, Paths: []string{declaration.Config}, Part: declaration.Layout()},
		{
			Kind: declaration.Shared, Paths: []string{"**/" + clientsDir + "/**"},
			Part: declaration.Cleanup(),
		},
	},
}

// Config records the workspace's modules, and the clients each imports, in dagger.toml.
//
// A module is a directory with a dagger-module.toml, which names it, and its
// clients are the modules its hand-written Go imports from
// internal/dagger/clients/. dagger.toml records both, so neither is written by
// hand: Config registers a module scope dagger.toml lacks, with the clients it
// imports, and removes one whose directory is gone; for a recorded module it
// adds and removes clients through Dagger's own Workspace API. Each scope it
// owns is written in one form, its clients sorted, after its module, so
// dagger.toml reads the same however a scope was added. It returns only
// dagger.toml, and removes every client directory no recorded client
// generates: the SDK never removes one, and its API leaves a removed client's
// directory behind. The rest of the generated code is the SDK generator's, so
// the two cannot disagree. The SDK and module settings are left as written.
// Its stale check fails when dagger.toml or the client directories no longer
// match the code.
// +generate
func (*DaggerGenerate) Config(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, configFiles, &cs, &err)

	src := configFiles.Source(ws)

	want, err := discoverConfig(ctx, src)
	if err != nil {
		return nil, err
	}

	contents, err := src.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read dagger.toml: %w", err)
	}

	have, err := recorded(contents)
	if err != nil {
		return nil, err
	}

	steps, removed, added := plan(have, want)

	orphans, err := orphanClients(ctx, src, want)
	if err != nil {
		return nil, err
	}

	out := src

	if len(steps) > 0 {
		edited := configFiles.Workspace(ws)
		for _, s := range steps {
			edited = s(edited)
		}

		out = out.WithFile(declaration.Config, edited.WithWorkdir(".").File(declaration.Config))
	}

	if out, err = withRegistrations(ctx, out, want, added); err != nil {
		return nil, err
	}

	if out, err = withCanonicalConfig(ctx, out); err != nil {
		return nil, err
	}

	for _, dir := range append(removed, orphans...) {
		out = out.WithoutDirectory(dir)
	}

	return out.Changes(src), nil
}

// config is the modules of a workspace and the clients of each, by directory.
type config struct {
	// names maps each local module's directory to its name.
	names map[string]string
	// clients maps each local module's directory to its clients' directories.
	clients map[string][]string
}

// discoverConfig returns the modules of src and the clients each one imports.
func discoverConfig(ctx context.Context, src *dagger.Directory) (config, error) {
	c := config{names: map[string]string{}, clients: map[string][]string{}}

	byName, err := moduleNames(ctx, src, c.names)
	if err != nil {
		return c, err
	}

	return c, importedClients(ctx, src, c, byName)
}

// moduleNames records in names the name each dagger-module.toml of src gives its
// directory, and returns the reverse map, each name's directory. Two modules may
// not share a name, since a client is imported by its module's name alone.
func moduleNames(
	ctx context.Context, src *dagger.Directory, names map[string]string,
) (map[string]string, error) {
	files, err := src.Glob(ctx, "**/"+moduleFile)
	if err != nil {
		return nil, fmt.Errorf("find modules: %w", err)
	}

	byName := map[string]string{}

	for _, f := range files {
		contents, err := src.File(f).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f, err)
		}

		var m struct {
			Name string `toml:"name"`
		}
		// Lenient: Dagger owns dagger-module.toml's keys, and this reads only the ones it needs.
		if err := toml.Unmarshal([]byte(contents), &m); err != nil || m.Name == "" {
			return nil, fmt.Errorf("%s names no module: %w", f, err)
		}

		dir := path.Dir(f)
		if other, taken := byName[m.Name]; taken {
			return nil, fmt.Errorf("%s and %s are both named %s", other, dir, m.Name)
		}

		names[dir], byName[m.Name] = m.Name, dir
	}

	return byName, nil
}

// clientFiles returns the Go files of src that mention a client, each once.
func clientFiles(ctx context.Context, src *dagger.Directory) ([]string, error) {
	hits, err := src.Search(ctx, clientSearch, dagger.DirectorySearchOpts{
		Globs: []string{gomodule.GoSources},
	})
	if err != nil {
		return nil, fmt.Errorf("find client imports: %w", err)
	}

	var files []string

	for i := range hits {
		file, err := hits[i].FilePath(ctx)
		if err != nil {
			return nil, err
		}

		if !slices.Contains(files, file) {
			files = append(files, file)
		}
	}

	return files, nil
}

// importedClients records in c.clients the clients each module of c imports from
// its hand-written Go, given byName, each module name's directory. The SDK's
// generated files are skipped: their imports follow dagger.toml rather than lead it.
func importedClients(
	ctx context.Context, src *dagger.Directory, c config, byName map[string]string,
) error {
	// The SDK's generated code imports what dagger.toml records; the authored code
	// says what it should record.
	authored, err := workspace.WithoutGenerated(ctx, src)
	if err != nil {
		return err
	}

	files, err := clientFiles(ctx, authored)
	if err != nil {
		return err
	}
	// A file is read for its import declarations, so a path that appears
	// only in a string, such as a test's expected output, is no import.
	for _, file := range files {
		contents, err := authored.File(file).Contents(ctx)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}

		parsed, err := parser.ParseFile(token.NewFileSet(), file, contents, parser.ImportsOnly)
		if err != nil {
			return fmt.Errorf("parse %s: %w", file, err)
		}

		dir := owner(c.names, file)

		for _, spec := range parsed.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}

			m := clientImport.FindStringSubmatch(imported)
			if m == nil {
				continue
			}

			if dir == "" || m[1] != c.names[dir] {
				return fmt.Errorf("%s imports a client of module %s, which it is not in", file, m[1])
			}

			client, ok := byName[m[2]]
			if !ok {
				return fmt.Errorf("%s imports a client of %s, which no %s names",
					file, m[2], moduleFile)
			}

			if !slices.Contains(c.clients[dir], client) {
				c.clients[dir] = append(c.clients[dir], client)
			}
		}
	}

	return nil
}

// owner returns the module directory among modules that file is in, the deepest
// one, or "" when it is in none.
func owner(modules map[string]string, file string) string {
	best := ""
	for dir := range modules {
		if workspace.Within(file, dir) && len(dir) > len(best) {
			best = dir
		}
	}

	return best
}

// recorded returns the local modules and clients a dagger.toml records.
func recorded(contents string) (config, error) {
	modules, err := daggertoml.Modules(contents)
	if err != nil {
		return config{}, err
	}

	clients, err := daggertoml.Clients(contents)
	if err != nil {
		return config{}, err
	}

	c := config{names: map[string]string{}, clients: clients}
	for name, dir := range modules {
		c.names[dir] = name
	}

	return c, nil
}

// orphanClients returns the client directories in src that no client want records
// generates. The SDK writes a client package for each recorded client but never
// removes one: a client dropped from dagger.toml leaves its package behind, where it
// still compiles and goes stale.
func orphanClients(ctx context.Context, src *dagger.Directory, want config) ([]string, error) {
	dirs, err := src.Glob(ctx, "**/"+clientsDir+"/*/")
	if err != nil {
		return nil, fmt.Errorf("find client directories: %w", err)
	}

	var orphans []string

	for _, dir := range dirs {
		dir = strings.TrimSuffix(dir, "/")
		module, _ := strings.CutSuffix(path.Dir(dir), "/"+clientsDir)

		recorded := slices.ContainsFunc(want.clients[module], func(c string) bool {
			return want.names[c] == path.Base(dir)
		})
		if !recorded {
			orphans = append(orphans, dir)
		}
	}

	return orphans, nil
}

// step is one edit of the workspace.
type step func(*dagger.Workspace) *dagger.Workspace

// plan returns the edits that turn have into want, in order: clients added in
// every recorded scope first, then clients removed and modules removed. A
// module dagger.toml does not record is not a step: it returns it in added, for
// withRegistrations. It also returns the directories of the clients it
// removes: removing a client deletes its generated code but leaves its
// directory, holding a manifest of no files, behind.
func plan(have, want config) (steps []step, removed, added []string) {
	dirs := slices.Sorted(maps.Keys(want.names))
	for _, dir := range dirs {
		if have.names[dir] == "" {
			// A new module is recorded whole, clients and all, by
			// withRegistrations.
			added = append(added, dir)

			continue
		}

		for _, client := range sortedDiff(want.clients[dir], have.clients[dir]) {
			steps = append(steps, func(w *dagger.Workspace) *dagger.Workspace {
				return w.WithWorkdir(dir).WithClient(relative(dir, client))
			})
		}
	}

	for _, dir := range dirs {
		for _, client := range sortedDiff(have.clients[dir], want.clients[dir]) {
			steps = append(steps, func(w *dagger.Workspace) *dagger.Workspace {
				// Removal names the target as dagger.toml records it.
				return w.WithWorkdir(dir).WithoutClient("./" + client)
			})
			name := cmp.Or(want.names[client], have.names[client], path.Base(client))
			removed = append(removed, path.Join(dir, clientsDir, name))
		}
	}

	for _, dir := range slices.Sorted(maps.Keys(have.names)) {
		if want.names[dir] == "" {
			name := have.names[dir]

			steps = append(steps, func(w *dagger.Workspace) *dagger.Workspace {
				return w.WithWorkdir(".").WithoutModule(name)
			})
		}
	}

	return steps, removed, added
}

// sortedDiff returns the elements of a not in b, sorted.
func sortedDiff(a, b []string) []string {
	var out []string

	for _, x := range a {
		if !slices.Contains(b, x) {
			out = append(out, x)
		}
	}

	slices.Sort(out)

	return out
}

// relative returns the path of target from dir, both relative to the workspace
// root, as a local module reference: ./ or ../ first.
func relative(dir, target string) string {
	up := strings.Repeat("../", strings.Count(dir, "/")+1)

	return up + target
}

// withRegistrations returns src with each module of c in added, which
// dagger.toml does not record, recorded at its end: its module, its Go SDK
// scope, and the clients its authored Go imports. It writes the text itself
// rather than through the Workspace API, whose every step generates the
// scope's code from what is recorded so far: a new module's code imports
// clients before any is recorded, so that code would not build.
func withRegistrations(
	ctx context.Context, src *dagger.Directory, c config, added []string,
) (*dagger.Directory, error) {
	if len(added) == 0 {
		return src, nil
	}

	contents, err := src.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read dagger.toml: %w", err)
	}

	have, err := recorded(contents)
	if err != nil {
		return nil, err
	}

	for _, dir := range added {
		if have.names[dir] != "" {
			return nil, fmt.Errorf("dagger.toml already records %s", dir)
		}

		clients := slices.Sorted(slices.Values(c.clients[dir]))
		contents = strings.TrimRight(contents, "\n") + "\n\n" + registration(dir, c.names[dir], clients)
	}

	return src.WithNewFile(declaration.Config, contents), nil
}

// withCanonicalConfig returns src with its dagger.toml written canonically, as
// canonical orders it and taplo formats it.
func withCanonicalConfig(ctx context.Context, src *dagger.Directory) (*dagger.Directory, error) {
	contents, err := src.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read dagger.toml: %w", err)
	}

	ordered, err := canonical(contents)
	if err != nil {
		return nil, err
	}

	staged := src.WithNewFile(declaration.Config, ordered)
	formatted := staged.WithChanges(taplo.New(taplo.TaploOpts{
		Source: staged,
		Args:   []string{"--colors", "never", "fmt", declaration.Config},
	}).Changes()).File(declaration.Config)

	written, err := formatted.Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("format dagger.toml: %w", err)
	}

	if written == contents {
		return src, nil
	}

	return src.WithNewFile(declaration.Config, written), nil
}

// registration returns the dagger.toml text that records the module dir named
// name, with clients, for withCanonicalConfig to format.
func registration(dir, name string, clients []string) string {
	return fmt.Sprintf("[modules.%s]\nsource = %q\n\n", name, dir) + scope(dir, name, clients)
}

// scope returns the dagger.toml text of the Go SDK scope of the module dir named
// name, with clients, sorted, for withCanonicalConfig to format.
func scope(dir, name string, clients []string) string {
	text := fmt.Sprintf("[sdks.go.scopes.%q]\nis-module = true\nname = %q\n", dir, name)
	if len(clients) == 0 {
		return text
	}

	quoted := make([]string, len(clients))
	for i, c := range slices.Sorted(slices.Values(clients)) {
		quoted[i] = fmt.Sprintf("%q", "./"+c)
	}

	return text + "clients = [" + strings.Join(quoted, ", ") + "]\n"
}
