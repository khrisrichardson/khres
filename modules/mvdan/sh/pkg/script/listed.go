// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package script

import "strings"

// Find is the argument list that makes shfmt list the shell scripts under the
// directory it runs in, one path a line, as Listed reads them: by a shell's
// extension, or by a shebang that names one.
func Find() []string {
	return []string{"-f", "."}
}

// Listed returns the scripts in out, what shfmt printed for Find, each by its
// path from the directory shfmt ran in.
func Listed(out string) []string {
	var files []string

	for line := range strings.Lines(out) {
		if file := strings.TrimPrefix(strings.TrimSpace(line), "./"); file != "" {
			files = append(files, file)
		}
	}

	return files
}
