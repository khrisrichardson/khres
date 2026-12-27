// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package install_test

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"chainguard.dev/apko/pkg/build/types"
	"chainguard.dev/apko/pkg/lock"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/pkg/locked/lockedtest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command/host"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/install"
)

// The tool the tests install: its module, its package at the version pinned, and
// the file of the package that is its binary.
const (
	module  = "tools/tool"
	name    = "tool"
	version = "1.2.3-r0"
	file    = "usr/bin/tool"
)

// executable returns an ELF file with one program header, of kind.
func executable(t *testing.T, kind uint32) []byte {
	t.Helper()

	header := elf.Header64{
		Ident: [elf.EI_NIDENT]byte{
			0x7f, 'E', 'L', 'F', byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT),
		},
		Type: uint16(elf.ET_EXEC), Machine: uint16(elf.EM_X86_64), Version: uint32(elf.EV_CURRENT),
		Phoff: 64, Ehsize: 64, Phentsize: 56, Phnum: 1, Shentsize: 64,
	}

	var out bytes.Buffer

	for _, part := range []any{header, elf.Prog64{Type: kind}} {
		if err := binary.Write(&out, binary.LittleEndian, part); err != nil {
			t.Fatal(err)
		}
	}

	return out.Bytes()
}

// workspace returns a workspace whose tool's module pins it at pinned, with a
// lock of version that names a package which holds contents.
func workspace(t *testing.T, pinned string, contents []byte) tree.Files {
	t.Helper()

	p := lockedtest.New(t, file, contents)
	held := lock.LockPkg{
		Name: name, Version: version, Checksum: p.Checksum(),
		Architecture: types.ParseArchitecture(runtime.GOARCH).ToAPK(),
	}
	lockedtest.Serve(t, slices.Concat(p.Control, p.Data), &held)

	return tree.Files{
		module + "/env.yaml": "TOOL: " + pinned + " # pin: pkg:apk/wolfi/" + name +
			" # kpt-set: ${https://packages.wolfi.dev/os?name=" + name + "}\n",
		module + "/" + install.LockFile: lockedtest.Lock(t, held),
	}
}

// binaryIn returns the path of the tool's binary, installed from files at at.
func binaryIn(t *testing.T, files tree.Files, at string) (string, error) {
	t.Helper()

	i := host.Installer{
		Cache: t.TempDir(),
		Forms: map[string]host.Form{cli.InstallWolfi: install.Form(files, nil)},
	}

	return i.Binary(t.Context(), &command.Tool{Module: module, Record: &cli.Record{
		CLI:     cli.CLI{Name: name},
		Install: cli.Install{Wolfi: &cli.WolfiInstall{Apk: name, BinPath: at}},
	}})
}

// TestForm checks that a tool's binary is the one in its locked package.
func TestForm(t *testing.T) {
	t.Parallel()

	want := executable(t, uint32(elf.PT_LOAD))

	path, err := binaryIn(t, workspace(t, version, want), "/"+file)
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Clean(path))
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("the binary holds %d bytes, %v; want the package's %d", len(got), err, len(want))
	}
}

// TestFormGoPin checks that a tool whose module pins its package in Go is the one
// the same pin in YAML installs.
func TestFormGoPin(t *testing.T) {
	t.Parallel()

	want := executable(t, uint32(elf.PT_LOAD))
	files := workspace(t, version, want)
	delete(files, module+"/env.yaml")

	files[module+"/pinned.go"] = "package main\n\nconst toolPin = \"" + version +
		"\" // pin: pkg:apk/wolfi/" + name + "\n"

	path, err := binaryIn(t, files, "/"+file)
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Clean(path))
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("the binary holds %d bytes, %v; want the package's %d", len(got), err, len(want))
	}
}

// TestFormRefuses checks what it installs no tool from.
func TestFormRefuses(t *testing.T) {
	t.Parallel()

	const at = "/" + file

	runs := executable(t, uint32(elf.PT_LOAD))
	unlocked := workspace(t, version, runs)
	delete(unlocked, module+"/"+install.LockFile)

	for what, tc := range map[string]struct {
		files    tree.Files
		at, want string
	}{
		"a lock of another version": {workspace(t, "1.2.4-r0", runs), at, "write its lock again"},
		"no lock":                   {unlocked, at, install.LockFile},
		"a binary not there":        {workspace(t, version, runs), "/usr/bin/none", "read usr/bin/none"},
		"a binary that needs libraries": {
			workspace(t, version, executable(t, uint32(elf.PT_INTERP))), at, "linked with Wolfi's libraries",
		},
		"a script": {workspace(t, version, []byte("#!/bin/sh\n")), at, "read the binary"},
	} {
		got, err := binaryIn(t, tc.files, tc.at)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %q, %v; want %q", what, got, err, tc.want)
		}
	}
}

// TestRegistered checks that the form is registered by its name in a record.
func TestRegistered(t *testing.T) {
	t.Parallel()

	if forms, _ := host.Forms(tree.Files{}); forms[cli.InstallWolfi] == nil {
		t.Errorf("host.Forms holds no %s", cli.InstallWolfi)
	}
}
