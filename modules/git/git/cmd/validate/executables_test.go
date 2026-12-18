// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/binary"
	"os"
	"runtime"
	"testing"
)

// pe returns an MZ header whose offset at 0x3c points at signature.
func pe(signature string) []byte {
	contents := make([]byte, 0x80)
	copy(contents, "MZ")
	binary.LittleEndian.PutUint32(contents[peHeaderOffset:], 0x40)

	return append(contents[:0x40], signature...)
}

func TestExecutable(t *testing.T) {
	for name, tc := range map[string]struct {
		contents []byte
		want     string
	}{
		"ELF":                     {[]byte("\x7fELF\x02\x01\x01\x00"), ELF},
		"Mach-O 64-bit":           {[]byte("\xcf\xfa\xed\xfe\x07\x00\x00\x01"), MachO},
		"Mach-O 32-bit":           {[]byte("\xce\xfa\xed\xfe\x07\x00\x00\x00"), MachO},
		"Mach-O big-endian":       {[]byte("\xfe\xed\xfa\xce\x00\x00\x00\x12"), MachO},
		"universal Mach-O":        {[]byte("\xca\xfe\xba\xbe\x00\x00\x00\x02"), MachO},
		"PE":                      {pe("PE\x00\x00"), PE},
		"a Java class file":       {[]byte("\xca\xfe\xba\xbe\x00\x00\x00\x41"), ""},
		"a universal header of 0": {[]byte("\xca\xfe\xba\xbe\x00\x00\x00\x00"), ""},
		"an MZ header alone":      {pe("XX\x00\x00"), ""},
		"text that begins MZ":     {[]byte("MZ is a monogram\n"), ""},
		"an MZ header cut short":  {[]byte("MZ\x00\x00"), ""},
		"text naming ELF":         {[]byte("ELF\n"), ""},
		"a PNG image":             {[]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR"), ""},
		"Go source":               {[]byte("package main\n"), ""},
		"an empty file":           {nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := executable(tc.contents); got != tc.want {
				t.Errorf("executable = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestExecutableBuilt plants a binary the Go toolchain wrote: the test's own.
func TestExecutableBuilt(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	contents, err := os.ReadFile(path) //nolint:gosec // G304: the test's own binary
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{"darwin": MachO, "windows": PE}[runtime.GOOS]
	if want == "" {
		want = ELF
	}

	if got := executable(contents); got != want {
		t.Errorf("executable of %s = %q, want %q", path, got, want)
	}
}
