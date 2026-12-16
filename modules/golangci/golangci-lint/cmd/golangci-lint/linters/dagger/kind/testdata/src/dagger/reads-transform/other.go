package main

import "dagger/reads-transform/internal/dagger"

var elsewhereFiles = directFiles

// take is a function of the package, which the rule holds too.
func take(ws *dagger.Workspace) bool { return ws == nil } // want `take reads the workspace directly`

func New(
	ws *dagger.Workspace, // want `New takes the workspace`
) *ReadsTransform {
	return nil
}
