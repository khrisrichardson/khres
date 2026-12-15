// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"fmt"
	"runtime/debug"

	"github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg/setters"
)

// envFile is the file a module pins its tools in.
const envFile = "env.yaml"

// InEnv returns err, an error reading a module's env.yaml, naming the file
// and the module whose it is, so an error that passes up through the modules
// that call this one says where to look. A Dagger module is built as the Go
// module dagger/<name>, so the running binary names it.
func InEnv(err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", envName(), err)
}

// envName returns how InEnv names the running module's env.yaml.
func envName() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return envFile
	}

	return envNameOf(info.Main.Path)
}

// envNameOf returns how InEnv names the env.yaml of the Go module path.
func envNameOf(path string) string {
	name, ok := DaggerModuleName(path)
	if !ok {
		return envFile
	}

	return name + "'s " + envFile
}

// pinOnce returns the error for a setter that pins found values, not one, with
// how to pin it: template is how the pin's comment writes it.
func pinOnce(found int, template string) error {
	return fmt.Errorf("%d values are pinned by %s, want 1: write it once, as "+
		"KEY: VALUE %s, with VALUE the value the setter pins",
		found, template, setters.Default.Comment(template))
}
