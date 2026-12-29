// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// errScopes says that the shortened configuration does not name the modules it
// was shortened to.
var errScopes = errors.New("the shortened dagger.toml does not name the modules it should")

// lockFile is Dagger's lock of the workspace, which pins what an SDK's module
// is loaded from.
const lockFile = "dagger.lock"

// Reach is the modules whose SDK code a change has an SDK's generator write
// again.
type Reach struct {
	// SDK is the SDK's name in the workspace's configuration.
	SDK string
	// Modules are the modules' directories, sorted.
	Modules []string
	// Of is how many modules the SDK's generator writes the code of.
	Of int
	// Every, when set, is why Modules are all of them, whatever the change
	// reaches.
	Every string
}

// Reached returns the modules of source whose SDK code changed, the paths that
// changed, has the generator named generator write again, and false for the
// generator of no SDK. They are:
//
//   - each module changed has a file of, its generated files among them, so one
//     edited by hand is written again;
//   - each module built from a file of changed outside its directory;
//   - each module that has one whose code changed as a client, directly or
//     through another, since its bindings say what the client's functions are.
//
// It is every module when changed has the workspace's configuration or its lock,
// or another file that the generator reads, no module's code, and in no
// module's directory: what a library requires, or what is left of a module that
// is gone. Which modules such a file reaches is not known.
func Reached(
	ctx context.Context, source tree.Tree, generator string, changed []string,
) (Reach, bool, error) {
	config, err := readConfig(ctx, source)
	if err != nil {
		return Reach{}, false, err
	}

	sdk, ok, err := sdkOf(config, generator)
	if err != nil || !ok {
		return Reach{}, false, err
	}

	scopes, err := daggertoml.Scopes(config, sdk)
	if err != nil {
		return Reach{}, false, err
	}

	r := Reach{SDK: sdk, Of: len(scopes)}

	code, err := ModuleCode(ctx, source)
	if err != nil {
		return Reach{}, false, err
	}

	dirs := slices.Concat(scopes, slices.Collect(maps.Keys(code)))

	unknown, err := unplaced(builtins[sdk].Generator, dirs, changed)
	if err != nil {
		return Reach{}, false, err
	}

	if unknown != "" {
		r.Modules, r.Every = scopes, unknown+" changed"

		return r, true, nil
	}

	clients, err := daggertoml.Clients(config)
	if err != nil {
		return Reach{}, false, err
	}

	built, err := builtFrom(code, builtins[sdk].Generator, changed)
	if err != nil {
		return Reach{}, false, err
	}

	for _, dir := range scopes {
		if slices.ContainsFunc(changed, func(f string) bool { return below(f, dir) }) ||
			slices.ContainsFunc(withClients(dir, clients), func(m string) bool { return built[m] }) {
			r.Modules = append(r.Modules, dir)
		}
	}

	return r, true, nil
}

// EveryModule returns the reach of a reconcile that runs every generator: each
// module whose SDK code the generator named generator writes, for the reason
// why. It returns false for the generator of no SDK.
func EveryModule(
	ctx context.Context, source tree.Tree, generator, why string,
) (Reach, bool, error) {
	config, err := readConfig(ctx, source)
	if err != nil {
		return Reach{}, false, err
	}

	sdk, ok, err := sdkOf(config, generator)
	if err != nil || !ok {
		return Reach{}, false, err
	}

	scopes, err := daggertoml.Scopes(config, sdk)

	return Reach{SDK: sdk, Modules: scopes, Of: len(scopes), Every: why}, err == nil, err
}

// Shorten returns config, the workspace's configuration, naming no other
// modules of the SDK than r's, so that the SDK's generator writes the code of
// those alone.
func (r Reach) Shorten(config string) (string, error) {
	short, err := daggertoml.WithScopes(config, r.SDK, r.Modules)
	if err != nil {
		return "", err
	}

	named, err := daggertoml.Scopes(short, r.SDK)
	if err != nil {
		return "", err
	}

	if !slices.Equal(named, r.Modules) {
		return "", fmt.Errorf("%w: it names %q, not %q", errScopes, named, r.Modules)
	}

	return short, nil
}

// String says of how many modules the SDK code is written, and which or why.
func (r Reach) String() string {
	switch {
	case r.Every != "":
		return fmt.Sprintf("SDK code of every module, %d, since %s", r.Of, r.Every)
	case len(r.Modules) == 0:
		return fmt.Sprintf("SDK code of 0 of %d modules", r.Of)
	default:
		return fmt.Sprintf("SDK code of %d of %d modules: %s",
			len(r.Modules), r.Of, strings.Join(r.Modules, ", "))
	}
}

// sdkOf returns the name of the SDK whose generator is named generator, and
// false when it is no SDK's.
func sdkOf(config, generator string) (sdk string, ok bool, err error) {
	sdks, err := daggertoml.SDKModules(config)
	if err != nil {
		return "", false, err
	}

	module, fn, _ := strings.Cut(generator, "/")
	if fn != sdkGenerator {
		return "", false, nil
	}

	for sdk, m := range sdks {
		if m == module {
			return sdk, true, nil
		}
	}

	return "", false, nil
}

// unplaced returns the first of changed that generator reads, that is not
// source a module's code would name, and that is in none of dirs, or "". The
// workspace's configuration and its lock are in none, and a module at the root
// has only the files beside it, since every other's are below it too.
func unplaced(generator model.Files, dirs, changed []string) (string, error) {
	for _, f := range changed {
		if f == model.Config || f == lockFile {
			return f, nil
		}
	}

	read := slices.DeleteFunc(generator.Read(), func(p string) bool {
		return p == model.DeclarationSources
	})

	if len(read) == 0 {
		return "", nil
	}

	matched, err := tree.Select(changed, read, nil)
	if err != nil {
		return "", err
	}

	for _, f := range matched {
		if !slices.ContainsFunc(dirs, func(dir string) bool {
			return below(f, dir) && (dir != "." || path.Dir(f) == ".")
		}) {
			return f, nil
		}
	}

	return "", nil
}

// builtFrom returns the modules of code, by directory, that are built from a
// file of changed, but for those generator writes whole: what they were
// generated from is what changes a module.
func builtFrom(
	code map[string][]string, generator model.Files, changed []string,
) (map[string]bool, error) {
	written := []string{}

	for _, o := range generator.Outputs {
		if o.Kind == model.Exclusive {
			written = append(written, o.Paths...)
		}
	}

	out := map[string]bool{}

	for dir, patterns := range code {
		if len(patterns) == 0 {
			continue
		}

		files, err := tree.Select(changed, patterns, written)
		if err != nil {
			return nil, fmt.Errorf("find what changed of %s: %w", dir, err)
		}

		if len(files) > 0 {
			out[dir] = true
		}
	}

	return out, nil
}

// below reports whether file is in the directory dir, or in one below it.
func below(file, dir string) bool {
	return dir == "." || strings.HasPrefix(file, path.Clean(dir)+"/")
}
