// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"path"
	"slices"
	"strings"
)

// Toolchains is the directory holding the workspace's projects, one per
// upstream repository: toolchains/<owner>/<repo>.
const Toolchains = "toolchains"

// roles are the directories under a project's cmd whose module does a job for
// the project, rather than build or run one of its tools.
var roles = []string{"generate", "transform", "validate"}

// IsRole reports whether dir, a directory under a project's cmd, holds a
// module that does a job for the project, generate, transform or validate,
// rather than one that builds or runs one of its tools.
func IsRole(dir string) bool {
	return slices.Contains(roles, dir)
}

// Project returns the name of the project that p is, or is in, such as
// o/r for toolchains/o/r/cmd/tool, and false for a
// path in no project.
func Project(p string) (string, bool) {
	parts := strings.Split(path.Clean(p), "/")
	if len(parts) < 3 || parts[0] != Toolchains {
		return "", false
	}

	return parts[1] + "/" + parts[2], true
}

// ProjectDir returns the directory of the project named name, such as
// toolchains/o/r for o/r.
func ProjectDir(name string) string {
	return path.Join(Toolchains, name)
}

// LocalModule reports whether a module source names a directory of the workspace,
// not a module elsewhere: a path whose first element holds no dot, as a host
// does, or starts with one, as ./ and .dagger do.
func LocalModule(source string) bool {
	first, _, _ := strings.Cut(source, "/")

	return !strings.Contains(first, ".") || strings.HasPrefix(first, ".")
}

// Within reports whether file is dir or inside it; every path is inside ".",
// the workspace root.
func Within(file, dir string) bool {
	return dir == "." || file == dir || strings.HasPrefix(file, dir+"/")
}
