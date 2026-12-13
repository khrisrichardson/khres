// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/golang/go/pkg/cbom"

	"dagger/kustomize/internal/dagger"
	cbomkittheia "dagger/kustomize/internal/dagger/clients/cbomkit-theia"
)

const (
	// binaryCBOM is the CBOM of the function's binary, which cbomkit-theia
	// enriches.
	binaryCBOM = "binary.cdx.json"
	// imageRoot is where the image's filesystem is staged for cbomkit-theia.
	imageRoot = "image"
)

// CBOM returns a CycloneDX cryptography bill of materials of the function's
// container image. The golang/go cbom package reads, from the binary's symbols,
// every cryptographic algorithm and protocol the function can run, each linked
// to the Go module that provides it. cbomkit-theia then adds what it finds in
// the image's filesystem, such as the certificates of the CA bundle.
func (f *KrmFunction) CBOM(
	ctx context.Context,
	// The container to run the function in.
	// +optional
	runtime *dagger.Container,
	// The version to give the workspace's modules the function is built from,
	// which a build from a directory leaves unknown: a Go module version, such
	// as the pseudo-version of the commit built.
	// +optional
	version string,
) (*dagger.File, error) {
	runtime = f.runtimeOr(runtime)

	bin, err := f.Binary()
	if err != nil {
		return nil, err
	}

	ctr, err := f.Container(ctx, runtime)
	if err != nil {
		return nil, err
	}

	fromBinary, err := binaryBOM(ctx, bin)
	if err != nil {
		return nil, err
	}

	staged := core.NewDirectory().
		WithDirectory(imageRoot, ctr.Rootfs()).
		WithNewFile(binaryCBOM, fromBinary)

	enriched, err := cbomkittheia.New(cbomkittheia.CbomkitTheiaOpts{Source: staged}).
		Dir().
		WithExec([]string{"--bom", binaryCBOM, imageRoot}).
		Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("enrich the function's CBOM: %w", err)
	}

	return f.stamped(ctx,
		core.NewDirectory().WithNewFile("cbom.cdx.json", enriched).File("cbom.cdx.json"),
		version, stampCycloneDX)
}

// binaryBOM returns the CBOM of bin, a Go executable, as CycloneDX JSON.
func binaryBOM(ctx context.Context, bin *dagger.File) (_ string, err error) {
	dir, err := os.MkdirTemp("", "cbom")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()

	if _, err = bin.Export(ctx, filepath.Join(dir, "function")); err != nil {
		return "", fmt.Errorf("export the function's binary: %w", err)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, root.Close()) }()

	r, err := root.Open("function")
	if err != nil {
		return "", err
	}

	defer func() { err = errors.Join(err, r.Close()) }()

	bom, err := cbom.BOM(r)
	if err != nil {
		return "", fmt.Errorf("the function's CBOM: %w", err)
	}

	var out bytes.Buffer

	err = cbom.Write(&out, bom)
	if err != nil {
		return "", err
	}

	return out.String(), nil
}
