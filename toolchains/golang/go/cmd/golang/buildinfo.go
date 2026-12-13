// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"debug/buildinfo"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"dagger/golang/internal/dagger"
)

// BuildVersion returns the version of the Go that built binary, such as
// go1.27.4, from the build information Go embeds in every binary it builds,
// read with debug/buildinfo, as go version reads it.
func (*Golang) BuildVersion(ctx context.Context, binary *dagger.File) (version string, err error) {
	dir, err := os.MkdirTemp("", "buildinfo")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()

	file := filepath.Join(dir, "binary")
	if _, err = binary.Export(ctx, file); err != nil {
		return "", fmt.Errorf("export the binary: %w", err)
	}

	info, err := buildinfo.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("read the Go that built the binary: %w", err)
	}

	return info.GoVersion, nil
}
