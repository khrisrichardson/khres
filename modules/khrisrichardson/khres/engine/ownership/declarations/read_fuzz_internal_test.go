// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"io/fs"
	"maps"
	"path"
	"reflect"
	"testing"
)

// FuzzDeclared checks that declared reads any source of a generator's module
// without failing the process, returns no declarations with an error, and
// reads the same declarations from the same source each time.
func FuzzDeclared(f *testing.F) {
	// testdata/fuzz keeps the declarations that once failed the process: one
	// in terms of itself, and calls and literals Go would not compile.
	main := path.Join(xDir, "main.go")

	f.Add(declaring[main])
	f.Add(`package main

import "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

var pinsFiles = declaration.Files{Inputs: []string{"a"}, Outputs: []declaration.Output{
	{Paths: append([]string{"b"}, "c"), Part: declaration.Field("image")},
}}
`)

	f.Fuzz(func(t *testing.T, code string) {
		files := maps.Clone(declaring)
		files[main] = code

		read := func(file string) (string, error) {
			if contents, ok := files[file]; ok {
				return contents, nil
			}

			if file == main {
				return "", fs.ErrNotExist
			}

			return declaringRead(file)
		}

		functions := map[string]string{xPins: xDir}

		got, err := declared(read, declaringList, declaringMods, functions)
		if err != nil {
			if got != nil {
				t.Errorf("declared = %v with %v", got, err)
			}

			return
		}

		again, err := declared(read, declaringList, declaringMods, functions)
		if err != nil || !reflect.DeepEqual(again, got) {
			t.Errorf("declared = %#v, then %#v, %v", got, again, err)
		}
	})
}
