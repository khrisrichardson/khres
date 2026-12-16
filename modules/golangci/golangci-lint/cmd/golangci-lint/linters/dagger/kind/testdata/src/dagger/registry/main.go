// A service that breaks the contract at every point.
package main

import "dagger/registry/internal/dagger"

type Registry struct { // want `Registry runs a service: it gives callers URL, a string field`
	Host string
}

func New( // want `New takes host, optional, whose default is the module's name, "registry"`
	// +optional
	// +default="zot"
	host string,
) *Registry {
	return &Registry{Host: host}
}

func (*Registry) Service(port int) *dagger.Service { // want `Service takes port: a service's Service takes nothing; what a run needs goes to New`
	_ = port
	return (&dagger.Container{}).AsService(dagger.ContainerAsServiceOpts{InsecureRootCapabilities: true}) // want `Service runs with the engine's root.capabilities: say why, in a comment that names them`
}
