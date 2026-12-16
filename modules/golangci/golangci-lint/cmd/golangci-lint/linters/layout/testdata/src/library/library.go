// Package library names directories of the repository's own layout.
package library

// Pattern names the modules directory.
const Pattern = "modules/*/*/go.mod" // want `"modules/\*/\*/go.mod" names the repository's own modules/ directory`

// Root names it bare.
const Root = "modules" // want `"modules" names the repository's own modules/ directory`

// Relative names docs through a leading ./.
var Relative = "./docs/index.md" // want `"./docs/index.md" names the repository's own docs/ directory`

// Raw names clusters in a raw string.
var Raw = `clusters/` // want "`clusters/` names the repository's own clusters/ directory"

// Elsewhere names a directory of the same name further down a path, and a
// prefix that only starts with one: neither is the repository's layout.
var Elsewhere = []string{"/srv/modules/x", "github.com/x/modules", "modulesx/y", "https://github.com/o/r/.github/workflows/"}
