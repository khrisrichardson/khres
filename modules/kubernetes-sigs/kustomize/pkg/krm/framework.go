// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package krm runs a transformer as a KRM function or over a package
// directory, and loads, indexes and selects the resources it reads.
package krm

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"k8s.io/klog/v2"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/kio"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// Permissions for the audit results directory and file.
const (
	resultsDirMode  = 0o750
	resultsFileMode = 0o600
)

// TransformerProcessor is implemented by components that mutate a ResourceList.
type TransformerProcessor interface {
	Process(ctx context.Context, rl *framework.ResourceList) error
}

// StandardRunnerConfig configures ExecuteStandardPipeline.
type StandardRunnerConfig struct {
	// PackagePath is the directory of resources to read and write back.
	PackagePath string
	// ResultsDir is where results.yaml is written; empty disables it.
	ResultsDir string
	// Failed is where the results of a run that fails are written, as a KRM function
	// writes them; nil disables it.
	Failed io.Writer
}

// ExecuteStandardPipeline refuses a package at cfg.PackagePath that contains a symlink, then
// reads the package, runs p over its resources and writes back what p changed (see
// writeChanged), with results written to cfg.ResultsDir. When p fails, it writes nothing back,
// and what p reported goes to cfg.Failed instead.
func ExecuteStandardPipeline(
	ctx context.Context, cfg StandardRunnerConfig, p TransformerProcessor,
) error {
	// The package is written back in place, so a symlink could redirect a write outside it.
	if err := PreFlightCheck(cfg.PackagePath); err != nil {
		return err
	}

	// Each file keeps its own sequence indentation should it be re-serialized.
	items, err := kio.LocalPackageReader{PackagePath: cfg.PackagePath, PreserveSeqIndent: true}.Read()
	if err != nil {
		return fmt.Errorf("read the package %s: %w", cfg.PackagePath, err)
	}

	read := slices.Clone(items)

	before := make(map[*yaml.RNode]*yaml.RNode, len(items))
	for _, item := range items {
		before[item] = item.Copy()
	}

	rl := &framework.ResourceList{Items: items}
	if err := p.Process(ctx, rl); err != nil {
		if cfg.Failed != nil {
			if writeErr := writeFailed(cfg.Failed, rl.Results, err); writeErr != nil {
				klog.ErrorS(writeErr, "failed to write the failed run's results")
			}
		}

		return err
	}

	if cfg.ResultsDir != "" && len(rl.Results) > 0 {
		if err := writeResults(cfg.ResultsDir, rl.Results); err != nil {
			klog.ErrorS(err, "failed to write audit results", "dir", cfg.ResultsDir)
		}
	}

	return writeChanged(cfg.PackagePath, read, before, rl.Items)
}

// PreFlightCheck walks packagePath and returns an error if it contains any symlink.
func PreFlightCheck(packagePath string) error {
	return filepath.WalkDir(packagePath, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("security violation: symlink detected at %s", path)
		}

		return nil
	})
}

func writeResults(dir string, results framework.Results) error {
	if err := os.MkdirAll(dir, resultsDirMode); err != nil {
		return err
	}

	out, err := yaml.Marshal(results)
	if err != nil {
		return fmt.Errorf("encode the results: %w", err)
	}

	return os.WriteFile(filepath.Join(dir, "results.yaml"), out, resultsFileMode)
}
