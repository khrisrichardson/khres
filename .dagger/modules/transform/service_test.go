// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	daggername "github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/dagger/name"
)

// TestServiceDecl checks that only the main object's Service method makes a
// module a service, and that its line is the method's.
func TestServiceDecl(t *testing.T) {
	const src = `package main

type ImageFactory struct{}

type other struct{}

func (other) Service() {}

func (m *ImageFactory) Service() {}
`

	line, ok, err := serviceDecl("main.go", src, daggername.MainObject("image-factory"))
	if err != nil || !ok || line != 9 {
		t.Errorf("serviceDecl = %d, %v, %v; want 9, true, nil", line, ok, err)
	}

	if _, ok, err := serviceDecl("main.go", src, daggername.MainObject("zot")); err != nil || ok {
		t.Errorf("a module without the method: ok = %v, err = %v", ok, err)
	}
}
