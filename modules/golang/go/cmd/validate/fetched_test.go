// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// TestUnfetched checks that a package that did not build for want of a module
// is told from one whose code does not compile, by the events go test 1.27
// writes for each.
func TestUnfetched(t *testing.T) {
	t.Parallel()

	const (
		proxy   = "file:///go/pkg/mod/cache/download"
		missing = "b/b.go:3:8: golang.org/x/text@v0.44.0: reading " + proxy +
			"/golang.org/x/text/@v/v0.44.0.zip: no such file or directory"
	)

	for name, tt := range map[string]struct {
		output string
		want   string
	}{
		"a module that was not fetched": {output: missing, want: "golang.org/x/text@v0.44.0"},
		"code that does not compile":    {output: "b/b.go:5:9: undefined: x"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r, err := read(`{"ImportPath":"x/text","Action":"build-output","Output":"` + tt.output + `\n"}
{"ImportPath":"x/text","Action":"build-fail"}
{"Action":"fail","Package":"` + examplePackage + `","FailedBuild":"x/text"}`)
			if err != nil {
				t.Fatal(err)
			}

			err = unfetched(r, proxy)
			if tt.want == "" && err != nil {
				t.Errorf("unfetched = %v; want none", err)
			}

			if tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("unfetched = %v; want it to name %s", err, tt.want)
			}
		})
	}
}
