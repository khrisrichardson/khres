// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// sdkName is the form of an SDK's name as dagger.toml records it, the key of
// its [sdks.<name>] table, such as go.
var sdkName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// An SDK is what the package that owns an SDK's language registers for it:
// what its generator declares, and what a module written with it is built
// from.
type SDK struct {
	// Generator is what the generator of the SDK declares it reads and
	// writes.
	Generator model.Files
	// Code are the patterns of the files a module written with the SDK is
	// built from, each relative to the module's directory, such as **/*.go.
	// A stand-in among them stands for the files its Discovery finds, of
	// which the module's are those below its directory, such as the files
	// its Go embeds.
	Code []string
	// Outside, when set, returns the patterns of the files outside the module
	// at dir, a directory of source, that the module is built from, relative
	// to the root of source. entrypoint is the directory of the entrypoint
	// the SDK generated for the module, or "" for none. It returns nothing for
	// a module another SDK writes, and an error where it cannot tell: an empty
	// answer says that a change outside the module does not affect it.
	Outside func(ctx context.Context, source tree.Tree, dir, entrypoint string) ([]string, error)
}

// builtins holds what the package that owns each SDK's language registers for
// it, by the SDK's name, and refusedBuiltins the error of each registration
// RegisterBuiltin refused.
var (
	builtins        = map[string]SDK{}
	refusedBuiltins []error
)

// RegisterBuiltin makes registered what the SDK named sdk is: what its
// generator declares it reads and writes, and what a module written with it is
// built from. The SDK's module, which dagger.toml's [sdks.<sdk>] records, is
// Dagger's, so it has no source in the workspace to declare it. The package
// that owns an SDK's language registers it from its init, as a database/sql
// driver registers itself, so a process that reads the generators'
// declarations, or the code of the modules, imports the owner and so has it.
// It refuses a name that is not one dagger.toml records an SDK by, a generator
// that writes nothing or writes to no path, an SDK whose modules are built
// from nothing, and an SDK already registered; an init returns no error, so
// RefusedBuiltins reports each it refused.
func RegisterBuiltin(sdk string, registered *SDK) {
	if err := addBuiltin(builtins, sdk, registered); err != nil {
		refusedBuiltins = append(refusedBuiltins, err)
	}
}

// addBuiltin adds registered to r as the SDK named sdk, or returns why
// RegisterBuiltin refuses it.
func addBuiltin(r map[string]SDK, sdk string, registered *SDK) error {
	if !sdkName.MatchString(sdk) {
		return fmt.Errorf("declarations: %q is not the name of an SDK", sdk)
	}

	if len(registered.Generator.Outputs) == 0 {
		return fmt.Errorf("declarations: the generator of the %s SDK declares nothing it writes", sdk)
	}

	for _, o := range registered.Generator.Outputs {
		if len(o.Paths) == 0 {
			return fmt.Errorf("declarations: the generator of the %s SDK declares an output "+
				"of no path", sdk)
		}
	}

	if len(registered.Code) == 0 {
		return fmt.Errorf("declarations: the modules of the %s SDK are built from nothing", sdk)
	}

	if _, ok := r[sdk]; ok {
		return fmt.Errorf("declarations: the %s SDK is registered twice", sdk)
	}

	r[sdk] = *registered

	return nil
}

// Builtins returns each registered SDK, by its name.
func Builtins() map[string]SDK {
	return maps.Clone(builtins)
}

// builtCode returns the patterns of what a module of any registered SDK is
// built from, sorted: a module's code is what any SDK's would be in its
// directory.
func builtCode() []string {
	var out []string
	for _, registered := range builtins {
		out = append(out, registered.Code...)
	}

	slices.Sort(out)

	return slices.Compact(out)
}

// outside returns the patterns of the files outside the module at dir of
// source that it is built from, as each registered SDK that says so finds
// them, given the directory of the module's entrypoint.
func outside(ctx context.Context, source tree.Tree, dir, entrypoint string) ([]string, error) {
	var out []string

	for _, name := range slices.Sorted(maps.Keys(builtins)) {
		find := builtins[name].Outside
		if find == nil {
			continue
		}

		found, err := find(ctx, source, dir, entrypoint)
		if err != nil {
			return nil, fmt.Errorf("find what %s is built from outside it: %w", dir, err)
		}

		out = append(out, found...)
	}

	return out, nil
}

// RefusedBuiltins returns an error naming each registration RegisterBuiltin
// refused, or nil when it refused none.
func RefusedBuiltins() error {
	return errors.Join(refusedBuiltins...)
}
