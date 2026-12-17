// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declared

import (
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/workspace"
)

// config records one module of the workspace, one from elsewhere, and the
// modules of two SDKs, Go's and Python's.
const config = `
[modules.go-sdk]
source = "github.com/dagger/go-sdk"

[sdks.go]
module = "go-sdk"

[modules.python-sdk]
source = "github.com/dagger/python-sdk"

[sdks.python]
module = "python-sdk"

[modules.x]
source = "cmd/x"

[modules.remote]
source = "github.com/a/b"
`

// The directory of config's workspace module, x, and generators of x and of
// the two SDKs.
const (
	xDir         = "cmd/x"
	xPins        = "x/pins"
	xA           = "x/a"
	goSDKGen     = "go-sdk/generate"
	pythonSDKGen = "python-sdk/generate"
)

// goSDK stands in for what the package that owns Go registers for the Go
// SDK's generator, which the engine's tests cannot import.
var goSDK = workspace.Files{
	Inputs: []string{"**/go.mod"},
	Outputs: []workspace.Output{{
		Kind: workspace.Exclusive, Paths: []string{"**/dagger.gen.go"},
	}},
}

// registered holds goSDK as the Go SDK's declaration, and none for Python.
var registered = map[string]workspace.Files{"go": goSDK}

// A workspace module's generator is read from its source, and an SDK's is what
// is registered for the SDK.
func TestPlace(t *testing.T) {
	inSource, builtin, err := place([]string{xPins, goSDKGen}, config, registered)
	if err != nil {
		t.Fatal(err)
	}

	if want := map[string]string{xPins: xDir}; !maps.Equal(inSource, want) {
		t.Errorf("in source = %v, want %v", inSource, want)
	}

	if want := (ownership.Declarations{goSDKGen: goSDK}); !reflect.DeepEqual(builtin, want) {
		t.Errorf("builtin = %v, want %v", builtin, want)
	}
}

// A generator of a module from elsewhere declares nothing, so place refuses it.
func TestPlaceRefuses(t *testing.T) {
	for _, name := range []string{"remote/gen", "go-sdk/other"} {
		if _, _, err := place([]string{name}, config, registered); err == nil {
			t.Errorf("place took %s", name)
		}
	}

	if _, _, err := place(nil, "[modules", registered); err == nil {
		t.Error("place parsed a malformed dagger.toml")
	}
}

// The generator of an SDK no package registers a declaration for is refused,
// with the SDK named.
func TestPlaceRefusesUnregisteredSDK(t *testing.T) {
	_, _, err := place([]string{pythonSDKGen}, config, registered)
	if err == nil || !strings.Contains(err.Error(), "the python SDK") {
		t.Errorf("place = %v, want an error naming the python SDK", err)
	}
}

// complete adds the builtins and fails when a generator declares nothing.
func TestComplete(t *testing.T) {
	got, err := complete(ownership.Declarations{xA: {}}, ownership.Declarations{goSDKGen: goSDK},
		[]string{xA, goSDKGen})
	if err != nil || len(got) != 2 {
		t.Errorf("complete = %v, %v", got, err)
	}

	_, err = complete(ownership.Declarations{}, nil, []string{"x/b", xA})
	if err == nil || !strings.HasSuffix(err.Error(), "x/a, x/b") {
		t.Errorf("complete = %v, want x/a and x/b undeclared", err)
	}
}
