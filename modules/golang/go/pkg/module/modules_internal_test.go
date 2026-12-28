// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
)

func TestGoModule(t *testing.T) {
	const dir = "a/b"

	tests := map[string]GoModule{
		"// x\nmodule \"dagger/go-validate\"\n\ngo 1.27.4\n": {
			Path: dir, Module: "dagger/go-validate", GoVersion: "1.27.4",
		},
		"module example.com/m // the module\n\ntoolchain go1.27.4\n" +
			"require (\n\tgolang.org/x/mod v0.43.0\n\texample.com/a v1.0.0 // indirect\n)\n": {
			Path: dir, Module: "example.com/m", Requires: []string{"golang.org/x/mod", "example.com/a"},
		},
		"go 1.27\n": {Path: dir, GoVersion: "1.27"},
		"":          {Path: dir},
	}
	for goMod, want := range tests {
		got, err := goModule(dir+"/go.mod", goMod)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("goModule(%q) = %+v, %v; want %+v", goMod, got, err, want)
		}
	}

	if _, err := goModule("a/go.mod", "module (\n"); err == nil {
		t.Error("goModule read a go.mod that does not parse")
	}
}

func TestEachRunsAllAtOnceAndJoins(t *testing.T) {
	mods := []GoModule{{Path: "c"}, {Path: "a"}, {Path: "b"}, {Path: "d"}}
	// Every call waits until all have started, so a bound on the fan-out
	// would leave the calls waiting and the test timing out.
	var started sync.WaitGroup
	started.Add(len(mods))

	err := Each(context.Background(), mods, func(_ context.Context, m GoModule) error {
		started.Done()
		started.Wait()

		if m.Path == "c" || m.Path == "a" {
			return errors.New("failed")
		}

		return nil
	})
	if err == nil || err.Error() != "a: failed\nc: failed" {
		t.Errorf("err = %v, want both failures, sorted and prefixed", err)
	}
}

func TestEachChangeKeepsModuleOrder(t *testing.T) {
	mods := []GoModule{{Path: "b"}, {Path: "a"}, {Path: "c"}}
	path := func(_ context.Context, m GoModule) (string, error) { return m.Path, nil }

	got, err := runEach(context.Background(), mods, path)
	if err != nil || !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Errorf("runEach = %q, %v; want results in module order", got, err)
	}
}

// A go.mod in a vendor directory, at any depth, is no module; one in a
// directory that only starts with vendor, or in testdata, is.
func TestVendored(t *testing.T) {
	for file, want := range map[string]bool{
		"vendor/x/go.mod":     true,
		"a/vendor/b/go.mod":   true,
		"vendor/go.mod":       true,
		goMod:                 false,
		"vendors/x/go.mod":    false,
		"a/testdata/m/go.mod": false,
	} {
		if got := vendored(file); got != want {
			t.Errorf("vendored(%q) = %v, want %v", file, got, want)
		}
	}
}
