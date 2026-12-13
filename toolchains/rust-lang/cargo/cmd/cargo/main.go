// Package main is a Dagger module for cargo, the Rust package manager, on the
// pinned Wolfi image's build-base layer with the pinned Rust toolchain.
//
// It installs Rust tools the way this workspace needs them: from crates.io, at
// the exact version a module pins, with cargo install --locked, so the build
// takes exactly the dependencies the Cargo.lock published in the crate pins.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	_ "embed"
	pathpkg "path"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg/wolfios"

	"dagger/cargo/internal/dagger"
	"dagger/cargo/internal/dagger/clients/wolfi"
)

// envFile pins the Wolfi Rust package, which its setter names.
//
//go:embed env.yaml
var envFile []byte

const (
	// tool is cargo's executable.
	tool = "cargo"
	// target is cargo's build directory.
	target = "/root/.cargo/target"
	// out is the root cargo install installs into.
	out = "/out"
)

// Cargo runs cargo on the pinned Wolfi image.
type Cargo struct{}

// Container returns the pinned Rust toolchain on the Wolfi build-base layer,
// with cargo as its entrypoint, and its registry and build directories in
// cache volumes, so a build the engine's cache misses recompiles only what
// changed since the volumes last filled.
func (*Cargo) Container() (*dagger.Container, error) {
	packages, err := wolfios.Packages(envFile)
	if err != nil {
		return nil, err
	}
	// Rust on the build-base layer, for crates whose build scripts compile C.
	return wolfi.New().BuildBase(wolfi.WolfiBuildBaseOpts{Packages: packages}).
		// cargo locks its registry cache itself, so the volume is not locked.
		WithMountedCache("/root/.cargo/registry", core.NewCacheVolume("cargo-registry")).
		// cargo locks its build directory too, and cargo install keeps what it
		// built there when CARGO_TARGET_DIR names it.
		WithMountedCache(target, core.NewCacheVolume("cargo-target")).
		WithEnvVariable("CARGO_TARGET_DIR", target).
		WithEntrypoint([]string{tool}), nil
}

// Install builds crate at exactly version from crates.io with cargo install
// --locked, and returns its executable bin. cargo verifies the crate against
// the checksum in the index.
func (m *Cargo) Install(
	// The crate, such as taplo-cli.
	crate string,
	// Its exact version: cargo install would read a bare version as ^version.
	version string,
	// The executable to return.
	bin string,
) (*dagger.File, error) {
	ctr, err := m.Container()
	if err != nil {
		return nil, err
	}

	return ctr.
		WithExec([]string{"install", "--locked", "--root", out, "--version", "=" + version, crate},
			dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		File(pathpkg.Join(out, "bin", bin)), nil
}
