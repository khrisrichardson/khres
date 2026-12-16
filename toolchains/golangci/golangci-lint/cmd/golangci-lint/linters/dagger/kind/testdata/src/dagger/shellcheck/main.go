// A Ctr whose type only shares a name with dagger.Container is no tool.
package main

import _ "dagger/shellcheck/internal/dagger"

type Container struct{}

type Shellcheck struct{ Ctr *Container }
