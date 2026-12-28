// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"

	"k8s.io/klog/v2"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/kio"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// Main is the main function of a transformer. Run with a directory argument, it updates the
// package in that directory in place, and when it fails writes what it found of each pin to
// stdout, as FailedResults reads it. Run without one, it is a KRM function, as kustomize and
// kpt run it, and writes nothing but its output. Run with --claims, it reads setters from
// stdin, one a line, and writes those it pins.
func Main(p TransformerProcessor) error {
	flags := flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	klog.InitFlags(flags)
	resultsDir := flags.String("results-dir", "",
		"directory to write results.yaml to, when updating a package directory")

	claims := flags.Bool("claims", false,
		"write those of the setters on stdin, one a line, that the transformer pins")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return fmt.Errorf("read the flags: %w", err)
	}

	if *claims {
		c, ok := p.(Claimer)
		if !ok {
			return errors.New("the transformer does not say which setters it pins")
		}

		return Claimed(os.Stdin, os.Stdout, c)
	}

	ctx := context.Background()
	if dir := flags.Arg(0); dir != "" {
		return ExecuteStandardPipeline(ctx,
			StandardRunnerConfig{PackagePath: dir, ResultsDir: *resultsDir, Failed: os.Stdout}, p)
	}

	return ExecuteFunction(ctx, os.Stdin, os.Stdout, p)
}

// Claimer is a transformer that says which setters it pins.
type Claimer interface {
	// Claims reports whether it pins setter, the text between ${ and }.
	Claims(setter string) bool
}

// Claimed writes to out those of the setters in, one a line, that c pins.
func Claimed(in io.Reader, out io.Writer, c Claimer) error {
	lines := bufio.NewScanner(in)
	w := bufio.NewWriter(out)

	for lines.Scan() {
		if setter := lines.Text(); c.Claims(setter) {
			if _, err := fmt.Fprintln(w, setter); err != nil {
				return fmt.Errorf("write a claim: %w", err)
			}
		}
	}

	if err := lines.Err(); err != nil {
		return fmt.Errorf("read the setters: %w", err)
	}

	if err := w.Flush(); err != nil {
		return fmt.Errorf("write the claims: %w", err)
	}

	return nil
}

// ExecuteFunction runs p as a KRM function: it reads a ResourceList from in, runs p over its
// items with the functionConfig, the Transformer that invoked the function, among them, and
// writes the items and results to out.
func ExecuteFunction(
	ctx context.Context, in io.Reader, out io.Writer, p TransformerProcessor,
) error {
	err := framework.Execute(framework.ResourceListProcessorFunc(
		func(rl *framework.ResourceList) error {
			cfg := rl.FunctionConfig
			if cfg == nil {
				return p.Process(ctx, rl)
			}

			rl.Items = append(rl.Items, cfg)
			err := p.Process(ctx, rl)
			// The functionConfig was never an item, so it is not written back as one.
			rl.Items = slices.DeleteFunc(rl.Items, func(n *yaml.RNode) bool { return n == cfg })

			return err
		}),
		&kio.ByteReadWriter{Reader: in, Writer: out, KeepReaderAnnotations: true})
	if err != nil {
		return fmt.Errorf("run the function: %w", err)
	}

	return nil
}
