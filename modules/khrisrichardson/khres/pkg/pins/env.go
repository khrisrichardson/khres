// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"fmt"
	"runtime/debug"
	"strings"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// EnvFile is the file a module pins its tools in, by its name.
const EnvFile = "env.yaml"

// GoFile is the Go file a module may pin its tools in instead, as constants, by its name.
const GoFile = "pinned.go"

// ModuleFiles are the patterns of the files a module pins its tools in, in either form.
var ModuleFiles = []string{"**/" + EnvFile, "**/" + GoFile}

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
		return EnvFile
	}

	return envNameOf(info.Main.Path)
}

// envNameOf returns how InEnv names the env.yaml of the Go module path: by
// the module's name, for the dagger/<name> path the Go SDK gives a Dagger
// module, and plainly for any other.
func envNameOf(path string) string {
	name, ok := strings.CutPrefix(path, "dagger/")
	if !ok || name == "" {
		return EnvFile
	}

	return name + "'s " + EnvFile
}

// pinOnce returns the error for a setter that pins found values, not one, with
// how to pin it: template is how the pin's comment writes it.
func pinOnce(found int, template string) error {
	return fmt.Errorf("%d values are pinned by %s, want 1: write it once, as "+
		"KEY: VALUE %s, with VALUE the value the setter pins",
		found, template, setters.Default.Comment(template))
}
