// A tool with a Ctr that cannot be rebuilt around another container.
package main

import "dagger/taplo/internal/dagger"

type Taplo struct{ Ctr *dagger.Container } // want `Taplo has a Ctr: a tool module with a Ctr has WithCtr`

func New(source *dagger.Directory) *Taplo { return nil }

func (*Taplo) Pinned() (string, error) { return "", nil }

// TaploCommand is a subcommand's binding; a method named Service that returns
// one runs no server, so the service contract does not apply.
type TaploCommand struct{}

func (*Taplo) Service() *TaploCommand { return nil }
