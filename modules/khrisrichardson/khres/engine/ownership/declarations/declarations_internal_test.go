// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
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
source = "github.com/a/b/cmd/r@abc"
`

// The directory of config's workspace module, x, and generators of x and of
// the two SDKs.
const (
	xDir         = "cmd/x"
	xPins        = "x/pins"
	xA           = "x/a"
	goSDKGen     = "go-sdk/generate"
	pythonSDKGen = "python-sdk/generate"
	remoteRef    = "github.com/a/b/cmd/r@abc"
	remoteGen    = "remote/gen"
)

// goSDK stands in for what the package that owns Go registers for the Go
// SDK's generator, which the engine's tests cannot import.
var goSDK = model.Files{
	Inputs: []string{"**/go.mod"},
	Outputs: []model.Output{{
		Kind: model.Exclusive, Paths: []string{"**/dagger.gen.go"},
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
var registered = map[string]SDK{goName: goRegistered}

// A workspace module's generator is read from its source, and an SDK's is what
// is registered for the SDK.
func TestPlace(t *testing.T) {
	p, err := place([]string{xPins, goSDKGen, remoteGen}, config, registered)
	if err != nil {
		t.Fatal(err)
	}

	if want := map[string]string{xPins: xDir}; !maps.Equal(p.inSource, want) {
		t.Errorf("in source = %v, want %v", p.inSource, want)
	}

	if want := map[string]string{remoteGen: remoteRef}; !maps.Equal(p.pinned, want) {
		t.Errorf("pinned = %v, want %v", p.pinned, want)
	}

	want := ownership.Declarations{goSDKGen: goSDK}
	if !reflect.DeepEqual(p.builtin, want) {
		t.Errorf("builtin = %v, want %v", p.builtin, want)
	}
}

// A generator of a module dagger.toml does not record, or of an SDK's module
// other than the SDK's own, declares nothing, and nor does one of an SDK that no
// package registers a declaration for, whose reason names the SDK.
func TestPlaceUndeclared(t *testing.T) {
	names := []string{"unknown/gen", "go-sdk/other", pythonSDKGen}

	p, err := place(names, config, registered)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range names {
		if p.undeclared[name] == nil {
			t.Errorf("place took %s", name)
		}
	}

	if err := p.undeclared[pythonSDKGen]; !strings.Contains(err.Error(), "the python SDK") {
		t.Errorf("the reason is %v, want one naming the python SDK", err)
	}

	if _, err := place(nil, "[modules", registered); err == nil {
		t.Error("place parsed a malformed dagger.toml")
	}
}

// Generators fails when a generator declares nothing, naming each with why. EachGenerator returns
// the others with it.
func TestDeclaredBeside(t *testing.T) {
	withBuiltins(t, registered)

	source := remoteTree(t)
	source[model.Config] = "[modules.remote]\nsource = \"" + remoteDir + "\"\n"
	names := []string{remoteWrite, "remote/other", "remote/another", "unknown/gen"}

	got, undeclared, err := EachGenerator(t.Context(), source, nil, names)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || len(got[remoteWrite].Outputs) != 2 || len(undeclared) != 3 {
		t.Errorf("EachGenerator = %v and %v, want remote/write and three others", got, undeclared)
	}

	_, err = Generators(t.Context(), source, nil, names)
	if err == nil || !strings.Contains(err.Error(), "unknown/gen is a generator of a module") ||
		!strings.HasSuffix(err.Error(), "declare no Files: remote/another, remote/other") {
		t.Errorf("Generators = %v, want each of the three named", err)
	}
}

// An output that no declaration may hold is refused, naming its generator.
func TestValid(t *testing.T) {
	floor := model.Files{Outputs: []model.Output{{
		Kind: model.Shared, Part: model.Field("a"), Floor: true,
	}}}

	err := valid(ownership.Declarations{xA: floor})
	if err == nil || !strings.HasPrefix(err.Error(), xA+": a floor") {
		t.Errorf("valid = %v, want x/a's floor of a part with no order refused", err)
	}
}
