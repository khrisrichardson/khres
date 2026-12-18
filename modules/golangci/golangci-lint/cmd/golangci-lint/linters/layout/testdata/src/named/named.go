// Package named names the repository it lives in.
package named

// Scheme names it as a scheme.
const Scheme = "example:pins" // want `"example:pins" names the repository github.com/owner/example`

// Prefix names it as an image prefix.
var Prefix = "example-" // want `"example-" names the repository github.com/owner/example`

// Domain names it in a domain.
var Domain = "git.example.dev" // want `"git.example.dev" names the repository`

// Imports are the repository's own import paths, which name it by design.
var Imports = []string{"github.com/owner/example", "github.com/owner/example/modules/x/pkg"}

// Words that only contain the name, or are another repository's path, do not.
var Words = []string{"examples", "counterexample", "github.com/other/example2"}
