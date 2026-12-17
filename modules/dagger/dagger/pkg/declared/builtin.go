// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declared

import (
	"errors"
	"fmt"
	"maps"
	"regexp"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// sdkName is the form of an SDK's name as dagger.toml records it, the key of
// its [sdks.<name>] table, such as go.
var sdkName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// builtins holds what the generator of each SDK declares, by the SDK's name,
// and refusedBuiltins the error of each registration RegisterBuiltin refused.
var (
	builtins        = map[string]workspace.Files{}
	refusedBuiltins []error
)

// RegisterBuiltin makes files what the generator of the SDK named sdk declares
// it reads and writes: the SDK's module, which dagger.toml's [sdks.<sdk>]
// records, is Dagger's, so it has no source in the workspace to declare it.
// The package that owns an SDK's language registers its declaration from its
// init, as a database/sql driver registers itself, so a process that reads the
// generators' declarations imports the owner and so has it. It refuses a name
// that is not one dagger.toml records an SDK by, a declaration that writes
// nothing or writes to no path, and an SDK already registered; an init returns
// no error, so RefusedBuiltins reports each it refused.
func RegisterBuiltin(sdk string, files workspace.Files) {
	if err := addBuiltin(builtins, sdk, files); err != nil {
		refusedBuiltins = append(refusedBuiltins, err)
	}
}

// addBuiltin adds files to r as the declaration of sdk, or returns why
// RegisterBuiltin refuses it.
func addBuiltin(r map[string]workspace.Files, sdk string, files workspace.Files) error {
	if !sdkName.MatchString(sdk) {
		return fmt.Errorf("declared: %q is not the name of an SDK", sdk)
	}

	if len(files.Outputs) == 0 {
		return fmt.Errorf("declared: the generator of the %s SDK declares nothing it writes", sdk)
	}

	for _, o := range files.Outputs {
		if len(o.Paths) == 0 {
			return fmt.Errorf("declared: the generator of the %s SDK declares an output "+
				"of no path", sdk)
		}
	}

	if _, ok := r[sdk]; ok {
		return fmt.Errorf("declared: the %s SDK is registered twice", sdk)
	}

	r[sdk] = files

	return nil
}

// Builtins returns what the generator of each registered SDK declares, by the
// SDK's name.
func Builtins() map[string]workspace.Files {
	return maps.Clone(builtins)
}

// RefusedBuiltins returns an error naming each registration RegisterBuiltin
// refused, or nil when it refused none.
func RefusedBuiltins() error {
	return errors.Join(refusedBuiltins...)
}
