// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

// A Given is what Dagger gives a function when it is called with no arguments: the files of the
// workspace at the default path of one of its arguments.
type Given struct {
	// Function is the function's name, <module>/<function>, and Argument the argument's.
	Function, Argument string
	// Files are the paths of the files, sorted, without those the argument ignores.
	Files []string
}
