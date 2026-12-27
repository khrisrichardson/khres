// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"reflect"
	"strings"
	"testing"
)

// A file a formatter could not format is an error that names it, once for each
// formatter, and no other warning is.
func TestSkipped(t *testing.T) {
	const log = `level=warning msg="[config_reader] The configuration option is deprecated"
level=warning msg="(gofmt) formatting file a.go: a.go:3:6: expected 'IDENT', found \"{\""
level=warning msg="(gofmt) formatting file a.go: a.go:3:6: expected 'IDENT', found \"{\""
level=warning msg="(goimports) formatting file b.go: b.go:1:1: expected 'package'"
`

	want := `golangci-lint skipped a file: (gofmt) formatting file a.go: ` +
		`a.go:3:6: expected 'IDENT', found "{"` + "\n" +
		`golangci-lint skipped a file: (goimports) formatting file b.go: ` +
		`b.go:1:1: expected 'package'`

	if err := skipped(log); err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}

	if err := skipped("level=warning msg=\"other\"\n"); err != nil {
		t.Errorf("got %v from a log that names no file", err)
	}
}

// Each file is formatted by the configuration nearest it, and those that none
// governs fail, each directory once.
func TestGovern(t *testing.T) {
	const root, nested = ".golangci.yml", "a/.golangci.toml"

	files := []string{"main.go", "a/a.go", "a/b/b.go", "ab/c.go", "ab/d.go"}

	got, err := govern(files, []string{root, nested})
	want := map[string][]string{
		root:   {files[0], files[3], files[4]},
		nested: {files[1], files[2]},
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("govern = %v, %v; want %v", got, err, want)
	}

	if got, err := govern(files, []string{nested}); err == nil ||
		!strings.Contains(err.Error(), "for ., ab,") {
		t.Errorf("govern = %v, %v; want both directories with no configuration named", got, err)
	}
}
