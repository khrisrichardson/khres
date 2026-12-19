// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration/model"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership"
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
var goSDK = declaration.Files{
	Inputs: []string{"**/go.mod"},
	Outputs: []declaration.Output{{
		Kind: declaration.Exclusive, Paths: []string{"**/dagger.gen.go"},
	}},
}

// embeds stands in the tests for a stand-in of what a module is built from:
// the files a module's code embeds.
const embeds = "test:embeds"

// goRegistered stands in for what the package that owns Go registers for the
// Go SDK: goSDK, and a module built from its Go files, go.mod and go.sum and
// what it embeds.
var goRegistered = SDK{
	Generator: goSDK, Code: []string{"**/*.go", "**/go.mod", "**/go.sum", embeds},
}

// registered holds goRegistered as the Go SDK, and none for Python.
var registered = map[string]SDK{"go": goRegistered}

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

	want := ownership.Declarations{goSDKGen: model.Files(goSDK)}
	if !reflect.DeepEqual(builtin, want) {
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
	builtins := ownership.Declarations{goSDKGen: model.Files(goSDK)}

	got, err := complete(ownership.Declarations{xA: {}}, builtins, []string{xA, goSDKGen})
	if err != nil || len(got) != 2 {
		t.Errorf("complete = %v, %v", got, err)
	}

	_, err = complete(ownership.Declarations{}, nil, []string{"x/b", xA})
	if err == nil || !strings.HasSuffix(err.Error(), "x/a, x/b") {
		t.Errorf("complete = %v, want x/a and x/b undeclared", err)
	}

	floor := model.Files{Outputs: []declaration.Output{{
		Kind: declaration.Shared, Part: declaration.Field("a"), Floor: true,
	}}}

	_, err = complete(ownership.Declarations{xA: floor}, nil, []string{xA})
	if err == nil || !strings.HasPrefix(err.Error(), xA+": a floor") {
		t.Errorf("complete = %v, want x/a's floor of a part with no order refused", err)
	}
}
