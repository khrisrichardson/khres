// Package elsewhere is no Dagger module.
package elsewhere

type Elsewhere struct{}

// Files fails when a file has a problem.
// +check
func (*Elsewhere) Files(workspace string) error { return nil }
