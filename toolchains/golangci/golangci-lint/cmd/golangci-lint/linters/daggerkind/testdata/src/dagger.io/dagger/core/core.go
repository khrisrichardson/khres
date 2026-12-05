// Package core stands in for the Dagger Go SDK's core types.
package core

type Container struct{}

type Directory struct{}

type File struct{}

type Changeset struct{}

type Workspace struct{}

type Service struct{}

type ContainerAsServiceOpts struct{ InsecureRootCapabilities bool }

func (*Container) AsService(ContainerAsServiceOpts) *Service { return &Service{} }
func (*Workspace) Directory(path string) *Directory          { return nil }
