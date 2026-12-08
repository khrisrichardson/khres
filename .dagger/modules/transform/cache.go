// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"slices"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/daggertoml"
)

// skipped returns the namespaces of the cache volumes that the module named
// name has no use for, as config, the workspace's dagger.toml, records the
// modules: of each of its modules that is neither that module nor among the
// clients it reaches, directly or through theirs, the namespace a volume it
// mounts is named by, mod(<name><path>). A namespace that is no module's, such
// as the SDK's, is never skipped.
func skipped(name, config string) ([]string, error) {
	modules, err := daggertoml.Modules(config)
	if err != nil {
		return nil, err
	}
	clients, err := daggertoml.Clients(config)
	if err != nil {
		return nil, err
	}
	dir, ok := modules[name]
	if !ok {
		return nil, fmt.Errorf("dagger.toml records no module %s", name)
	}
	reached := map[string]bool{dir: true}
	for next := []string{dir}; len(next) > 0; {
		d := next[0]
		next = next[1:]
		for _, c := range clients[d] {
			if !reached[c] {
				reached[c] = true
				next = append(next, c)
			}
		}
	}
	out := []string{}
	for n, d := range modules {
		if !reached[d] {
			out = append(out, "mod("+n+d+")")
		}
	}
	slices.Sort(out)
	return out, nil
}
