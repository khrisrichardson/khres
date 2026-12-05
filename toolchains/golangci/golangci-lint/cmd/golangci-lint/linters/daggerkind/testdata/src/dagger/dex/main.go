// A service that keeps the contract.
package main

import (
	"context"
	"dagger/dex/internal/dagger"
)

type Dex struct {
	Host string
	URL  string
}

func New(
	// The name the service is bound under.
	// +optional
	// +default="dex"
	host string,
) *Dex {
	return &Dex{Host: host, URL: "http://" + host + ":5556"}
}

// Service returns Dex. Its init needs the engine's root
// capabilities.
func (*Dex) Service(context.Context) *dagger.Service {
	return (&dagger.Container{}).AsService(dagger.ContainerAsServiceOpts{InsecureRootCapabilities: true})
}
