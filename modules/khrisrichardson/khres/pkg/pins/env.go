// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

// GoFile is the Go file a module pins its tools in, as constants, by its name.
const GoFile = "pinned.go"

// EnvFile is a YAML file that may hold pins beside a module, by its name. The pins in it
// move as every other does, but no module's code reads them.
const EnvFile = "env.yaml"

// ModuleFiles are the patterns of the files that hold the pins beside a module.
var ModuleFiles = []string{"**/" + EnvFile, "**/" + GoFile}
