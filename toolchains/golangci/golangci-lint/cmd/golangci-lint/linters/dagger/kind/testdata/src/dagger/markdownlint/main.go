// A tool that installs when it runs: no Ctr, but a New that takes a source,
// without a path, and no Pinned.
package main

import "dagger/markdownlint/internal/dagger"

type Markdownlint struct{ Source *dagger.Directory } // want `Markdownlint wraps a tool: a tool module has Pinned`

func New(source *dagger.Directory, args []string) *Markdownlint { return nil } // want `New takes \(source, args\): a tool module's New takes a prefix of \(source, path, args\)`
