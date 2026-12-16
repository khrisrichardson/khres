// A runtime: no Ctr, no source, so no tool contract.
package main

import "dagger/npm/internal/dagger"

type Npm struct{}

func (*Npm) Container() *dagger.Container { return nil }
