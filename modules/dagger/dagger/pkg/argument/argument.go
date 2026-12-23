// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package argument says where a tool module mounts a Dagger File, Directory
// or Secret it passes to its CLI, and how it passes the path: so a caller
// hands the CLI the value itself, identified by its content, rather than a
// path it must first arrange to exist in the CLI's container.
package argument

import (
	"path"
	"slices"
	"strconv"
)

// Root is where a tool module mounts the files and directories it passes.
const Root = "/arguments"

// Stdin is the directory under Root of the file it passes as standard input,
// which takes no position in the arguments.
const Stdin = "stdin"

// SecretRoot is where it mounts a secret it passes as a file: /run/secrets,
// where Docker and Compose mount a container's secrets.
const SecretRoot = "/run/secrets"

// Path returns where the value args passes next is mounted under root: in a
// directory of its own, named for its position in args, as name, or the
// directory itself when name is "". Each value passed takes a position, so
// two never share a path, a flag passed twice included. With root "", the
// path is relative, for a directory of arguments mounted at Root.
func Path(root string, args []string, name string) string {
	return path.Join(root, strconv.Itoa(len(args)), name)
}

// Appended returns args with value passed after flag, as the argument that
// follows it, which every flag parser the tool modules bind reads (Go's flag,
// pflag and kingpin), or as a positional argument when flag is "".
func Appended(args []string, flag, value string) []string {
	if flag == "" {
		return append(slices.Clone(args), value)
	}

	return append(slices.Clone(args), flag, value)
}
