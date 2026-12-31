// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"dagger.io/dagger/core"
	"golang.org/x/mod/sumdb/dirhash"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
)

const (
	// privateHost is one that no network has, so only a directory has its modules.
	privateHost = "corp.invalid"
	// privateLibrary is a private module, and privateVersion the one release of it.
	privateLibrary = privateHost + "/planted/library"
	privateVersion = "v1.0.0"
	privateGoMod   = "module " + privateLibrary + "\n\ngo 1.24\n"

	// mismatch is what Go says of a module that is not the one go.sum names.
	mismatch = "checksum mismatch"

	// failsWithAnswer is a test that fails when the library is the one that go.sum names.
	failsWithAnswer = `package main

import (
	"testing"

	"` + privateLibrary + `"
)

func TestPlanted(t *testing.T) {
	if library.Answer == 42 {
		t.Error("planted")
	}
}
`
)

// privateControls returns the controls of a test whose module requires a private one,
// which is read from a directory, never from its host.
func privateControls() ([]control.Control, error) {
	released, sum, err := privateModule(privateVersion, "42")
	if err != nil {
		return nil, err
	}

	changed, _, err := privateModule(privateVersion, "7")
	if err != nil {
		return nil, err
	}

	// The first line of go.sum ends in the hash of the right zip.
	line, _, _ := strings.Cut(sum, "\n")
	vouched := changed.WithNewFile(privateLibrary+"/@v/"+privateVersion+".ziphash",
		line[strings.LastIndexByte(line, ' ')+1:])

	another, _, err := privateModule("v1.1.0", "42")
	if err != nil {
		return nil, err
	}

	on := func(private string, modules *core.Directory) func(context.Context) error {
		m := &GoModule{
			Path: ".", Private: private, PrivateModules: modules,
			Source: goModule(plantedGoMod+"\nrequire "+privateLibrary+" "+privateVersion+"\n").
				WithNewFile("go.sum", sum).WithNewFile(plantedTest, failsWithAnswer),
		}

		return m.Test
	}

	return []control.Control{
		{
			Check: testCheck, Input: "a test that a private module fails",
			Want: outcome.Findings, At: plantedPackage, Says: ruleFailingTest,
			Run: on(privateHost, released),
		},
		{
			Check: testCheck, Input: "a private module that is not what go.sum says",
			Want: outcome.CouldNotRun, Says: mismatch, Run: on(privateHost, changed),
		},
		{
			Check: testCheck, Input: "a changed private module with the right one's .ziphash",
			Want: outcome.CouldNotRun, Says: mismatch, Run: on(privateHost, vouched),
		},
		{
			Check: testCheck, Input: "a private module without the version required",
			Want: outcome.CouldNotRun, Says: privateLibrary + "@" + privateVersion,
			Run: on(privateHost, another),
		},
		{
			Check: testCheck, Input: "a private module that is not named as one",
			Want: outcome.CouldNotRun, Says: "private patterns do not name it",
			Run: on("example.com", released),
		},
	}, nil
}

// privateModule returns version of the private library, whose Answer is answer, laid out
// as a Go module proxy serves it, and the go.sum of a module that requires it.
func privateModule(version, answer string) (*core.Directory, string, error) {
	const readable = 0o600

	archive, err := privateZip(version, answer)
	if err != nil {
		return nil, "", fmt.Errorf("zip the planted private module: %w", err)
	}

	dir, err := os.MkdirTemp("", "private")
	if err != nil {
		return nil, "", err
	}

	// Dagger's own new files hold text only.
	at := filepath.Join(dir, version+".zip")

	err = os.WriteFile(at, archive, readable)
	if err != nil {
		return nil, "", err
	}

	sum, err := dirhash.HashZip(at, dirhash.Hash1)
	if err != nil {
		return nil, "", fmt.Errorf("hash the planted private module: %w", err)
	}

	modSum, err := dirhash.Hash1([]string{goMod}, func(string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(privateGoMod)), nil
	})
	if err != nil {
		return nil, "", fmt.Errorf("hash the planted private module's go.mod: %w", err)
	}

	versions := privateLibrary + "/@v/" + version
	required := privateLibrary + " " + version

	return core.NewDirectory().
			WithNewFile(versions+".info", `{"Version":"`+version+`"}`).
			WithNewFile(versions+".mod", privateGoMod).
			WithFile(versions+".zip", core.NewHost().File(at)),
		required + " " + sum + "\n" + required + "/" + goMod + " " + modSum + "\n", nil
}

// privateZip returns the zip of version of the private library, whose Answer is answer.
//
//nolint:wrapcheck // privateModule, its one caller, says what failed.
func privateZip(version, answer string) ([]byte, error) {
	var archive bytes.Buffer

	w := zip.NewWriter(&archive)

	for name, contents := range map[string]string{
		goMod: privateGoMod, "library.go": "package library\n\nconst Answer = " + answer + "\n",
	} {
		file, err := w.Create(privateLibrary + "@" + version + "/" + name)
		if err != nil {
			return nil, err
		}

		if _, err := io.WriteString(file, contents); err != nil {
			return nil, err
		}
	}

	if err := w.Close(); err != nil {
		return nil, err
	}

	return archive.Bytes(), nil
}
