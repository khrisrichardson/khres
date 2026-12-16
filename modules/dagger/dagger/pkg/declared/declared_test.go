// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declared

import (
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership"
)

// config records one module of the workspace, one from elsewhere, and the Go
// SDK's.
const config = `
[modules.go-sdk]
source = "github.com/dagger/go-sdk"

[sdks.go]
module = "go-sdk"

[modules.x]
source = "cmd/x"

[modules.remote]
source = "github.com/a/b"
`

// The directory of config's workspace module, x, and generators of x and of the
// Go SDK.
const (
	xDir     = "cmd/x"
	xPins    = "x/pins"
	xA       = "x/a"
	goSDKGen = "go-sdk/generate"
)

// A workspace module's generator is read from its source, and the Go SDK's is
// GoSDK.
func TestPlace(t *testing.T) {
	inSource, builtin, err := place([]string{xPins, goSDKGen}, config)
	if err != nil {
		t.Fatal(err)
	}

	if want := map[string]string{xPins: xDir}; !maps.Equal(inSource, want) {
		t.Errorf("in source = %v, want %v", inSource, want)
	}

	if want := (ownership.Declarations{goSDKGen: GoSDK}); !reflect.DeepEqual(builtin, want) {
		t.Errorf("builtin = %v, want %v", builtin, want)
	}
}

// A generator of a module from elsewhere declares nothing, so place refuses it.
func TestPlaceRefuses(t *testing.T) {
	for _, name := range []string{"remote/gen", "go-sdk/other"} {
		if _, _, err := place([]string{name}, config); err == nil {
			t.Errorf("place took %s", name)
		}
	}

	if _, _, err := place(nil, "[modules"); err == nil {
		t.Error("place parsed a malformed dagger.toml")
	}
}

// complete adds the builtins and fails when a generator declares nothing.
func TestComplete(t *testing.T) {
	got, err := complete(ownership.Declarations{xA: {}}, ownership.Declarations{goSDKGen: GoSDK},
		[]string{xA, goSDKGen})
	if err != nil || len(got) != 2 {
		t.Errorf("complete = %v, %v", got, err)
	}

	_, err = complete(ownership.Declarations{}, nil, []string{"x/b", xA})
	if err == nil || !strings.HasSuffix(err.Error(), "x/a, x/b") {
		t.Errorf("complete = %v, want x/a and x/b undeclared", err)
	}
}
