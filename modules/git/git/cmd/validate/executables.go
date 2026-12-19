// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"encoding/binary"
)

// The formats of executable binaries.
const (
	ELF   = "ELF"
	MachO = "Mach-O"
	PE    = "PE"
)

const (
	// machHeaderStart is how much of a Mach-O file tells one apart: its magic
	// number and, in a universal file, the count of architectures after it.
	machHeaderStart = 8
	// peHeaderOffset is where an MZ header holds the offset of the PE
	// signature.
	peHeaderOffset = 0x3c
	// javaMajorFirst is the first major version of a Java class file, which
	// begins with the magic number of a universal Mach-O file too. The count of
	// architectures that follows that number in a universal file is below it,
	// and the version that follows it in a class file is at least it.
	javaMajorFirst = 45
)

// peSignature is what a PE image holds where its MZ header points.
var peSignature = []byte("PE\x00\x00")

// executable returns the format of contents, the file's, when it is an
// executable binary, known by its magic number: ELF, Mach-O, or PE. It returns
// "" for any other file.
func executable(contents []byte) string {
	switch {
	case bytes.HasPrefix(contents, []byte(elf.ELFMAG)):
		return ELF
	case isMachO(contents):
		return MachO
	case isPE(contents):
		return PE
	}

	return ""
}

// isMachO reports whether contents begin as a Mach-O file, in either byte
// order, or as a universal one, which holds a Mach-O file per architecture.
func isMachO(contents []byte) bool {
	if len(contents) < machHeaderStart {
		return false
	}

	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		if m := order.Uint32(contents); m == macho.Magic32 || m == macho.Magic64 {
			return true
		}
	}

	count := binary.BigEndian.Uint32(contents[4:])

	return binary.BigEndian.Uint32(contents) == macho.MagicFat && count > 0 &&
		count < javaMajorFirst
}

// isPE reports whether contents begin as a PE image: an MZ header pointing at
// the PE signature.
func isPE(contents []byte) bool {
	if !bytes.HasPrefix(contents, []byte("MZ")) || len(contents) < peHeaderOffset+4 {
		return false
	}

	offset := uint64(binary.LittleEndian.Uint32(contents[peHeaderOffset:]))

	return uint64(len(contents)) >= offset+uint64(len(peSignature)) &&
		bytes.Equal(contents[offset:offset+uint64(len(peSignature))], peSignature)
}
