// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cbom

import (
	"debug/elf"
	"debug/gosym"
	"fmt"
	"net/url"
	"strings"
)

// functions returns the name of every function a Go ELF executable links, as
// its pclntab records them. The linker keeps only the functions the program can
// reach, and the pclntab survives -ldflags=-s, so the names are what the binary
// can run, stripped or not.
func functions(f *elf.File) ([]string, error) {
	pcln := f.Section(".gopclntab")

	text := f.Section(".text")
	if pcln == nil || text == nil {
		return nil, errNotGo
	}

	data, err := pcln.Data()
	if err != nil {
		return nil, fmt.Errorf("read .gopclntab: %w", err)
	}

	table, err := gosym.NewTable(nil, gosym.NewLineTable(data, text.Addr))
	if err != nil {
		return nil, fmt.Errorf("parse .gopclntab: %w", err)
	}

	names := make([]string, 0, len(table.Funcs))
	for i := range table.Funcs {
		names = append(names, table.Funcs[i].Name)
	}

	return names, nil
}

// symbol is a function's name, split into its package's import path and the
// rest, such as crypto/sha256 and New, or crypto/internal/fips140/ecdh and
// ECDH[go.shape.*crypto/internal/fips140/nistec.P256Point].
type symbol struct {
	pkg, rest string
}

// parse splits name, a function's name in a pclntab, into its package and the
// rest. The package ends at the first dot after the last slash before any type
// argument list, and the linker escapes a dot within its last element as %2e,
// as in crypto/internal/entropy/v1%2e0%2e0.Seed. It returns false for a name
// with no package, such as a compiler-generated type:.eq function.
func parse(name string) (symbol, bool) {
	head := name
	if i := strings.IndexByte(head, '['); i >= 0 {
		head = head[:i]
	}

	slash := strings.LastIndexByte(head, '/')

	dot := strings.IndexByte(head[slash+1:], '.')
	if dot < 0 {
		return symbol{}, false
	}

	dot += slash + 1
	// The linker writes each byte of an import path that may not appear in a
	// symbol name as %xx, which a path segment's unescaping reverses.
	pkg, err := url.PathUnescape(name[:dot])
	if err != nil || strings.Contains(pkg, ":") {
		return symbol{}, false
	}

	return symbol{pkg: pkg, rest: name[dot+1:]}, true
}

// isInit reports whether s is a package's initializer or a closure within it.
// A package linked for its initializer alone has nothing the program can call.
func (s symbol) isInit() bool {
	return s.rest == "init" || strings.HasPrefix(s.rest, "init.")
}

// typeArgs returns the type argument list of a generic instantiation, such as
// [go.shape.*crypto/internal/fips140/nistec.P256Point], and "" for a function
// that is not one.
func (s symbol) typeArgs() string {
	if i := strings.IndexByte(s.rest, '['); i >= 0 {
		return s.rest[i:]
	}

	return ""
}
