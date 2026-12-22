// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/transform/internal/dagger"
)

// Caches returns plan, as reconcile plan gives it, with the cache volumes of
// each module's check job: skip, the namespaces of the volumes the job has no
// use for, of the modules it does not reach through its clients, and keep,
// those it keeps for its own later runs, of the module and its own clients.
// Which volumes a job restores and saves is this repository's CI policy, to
// keep its caches within what GitHub keeps for a repository, so it lives here,
// not in the plan.
func (*Transform) Caches(
	ctx context.Context,
	ws *dagger.Workspace,
	// The plan, as JSON, as reconcile plan returns it.
	plan string,
) (string, error) {
	config, err := declaration.Files{Inputs: []string{declaration.Config}}.Source(ws).
		File(declaration.Config).Contents(ctx)
	if err != nil {
		return "", err
	}

	return withCaches(plan, config)
}

// withCaches returns plan with each module's skip and keep, as config, the
// workspace's dagger.toml, records the modules. It keeps every other field of
// each module as plan has it.
func withCaches(plan, config string) (string, error) {
	var modules []map[string]any
	if err := json.Unmarshal([]byte(plan), &modules); err != nil {
		return "", fmt.Errorf("read the plan: %w", err)
	}

	for _, m := range modules {
		name, ok := m["daggerModule"].(string)
		if !ok {
			return "", fmt.Errorf("a module of the plan has no name: %v", m)
		}

		skip, err := skipped(name, config)
		if err != nil {
			return "", err
		}

		keep, err := kept(name, config)
		if err != nil {
			return "", err
		}

		m["skip"], m["keep"] = skip, keep
	}

	b, err := json.Marshal(modules)

	return string(b), err
}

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
			out = append(out, namespace(n, d))
		}
	}

	slices.Sort(out)

	return out, nil
}

// kept returns the namespaces of the cache volumes that the check job of the
// module named name keeps for its own later runs, as config, the workspace's
// dagger.toml, records the modules: that module's and those of its own
// clients, the tools its checks drive, such as Go's test results or
// golangci-lint's analysis, which no reconcile fills. What a client of its
// clients fills, such as Go's builds under golangci-lint, a reconcile fills
// too, so a job keeps none of it: the caches stay within what GitHub keeps
// for a repository.
func kept(name, config string) ([]string, error) {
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

	own := map[string]bool{dir: true}
	for _, c := range clients[dir] {
		own[c] = true
	}

	out := []string{}

	for n, d := range modules {
		if own[d] {
			out = append(out, namespace(n, d))
		}
	}

	slices.Sort(out)

	return out, nil
}

// namespace returns the namespace of the cache volumes the module named name,
// at dir, mounts.
func namespace(name, dir string) string {
	return "mod(" + name + dir + ")"
}
