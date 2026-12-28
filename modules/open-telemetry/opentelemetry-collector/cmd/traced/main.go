// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Command traced prints, as JSON, the summary pkg/traced makes of the spans in
// a collector's file: traced -job NAME FILE. A missing file has no spans: the
// collector writes it only once a span arrives.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/khrisrichardson/khres/modules/open-telemetry/opentelemetry-collector/pkg/traced"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "traced:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("traced", flag.ContinueOnError)

	job := flags.String("job", "", "the job the spans are of")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("read the flags: %w", err)
	}

	if *job == "" || flags.NArg() != 1 {
		return errors.New("usage: traced -job NAME FILE")
	}

	spans, err := read(flags.Arg(0))
	if err != nil {
		return err
	}

	err = json.NewEncoder(out).Encode(traced.Summarize(*job, spans))
	if err != nil {
		return fmt.Errorf("write the summary: %w", err)
	}

	return nil
}

func read(path string) ([]traced.Span, error) {
	f, err := os.Open(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	defer func() { _ = f.Close() }()

	return traced.Read(f)
}
