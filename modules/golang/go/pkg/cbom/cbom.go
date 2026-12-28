// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package cbom writes a cryptography bill of materials (CBOM) of a Go
// executable: the cryptographic algorithms and protocols it can run, as
// CycloneDX 1.6 cryptographic-asset components, each provided by the Go module
// that implements it.
//
// It reads the executable, not its source. Go's linker keeps only the
// functions a program can reach, so a function in the binary's symbol table is
// one it can run, and a table maps the packages, types and generic
// instantiations that implement cryptography to what they implement. A
// generic instantiation names its type arguments, which is how an ECDSA over
// P-256 is told from one over P-384. The linker keeps every method of a type
// that is converted to an interface whose method of the same name is called,
// so what it keeps can be more than what a program calls. So does Go's FIPS
// 140-3 module, whose packages each register a self-test of their algorithm,
// which runs when FIPS 140-3 mode is on. A thin wrapper whose functions are
// all inlined leaves no symbol, but the package it wraps keeps the algorithm's
// own code, such as a block function or assembly, which is not inlined.
//
// What a binary decides at run time, such as an AES key's size or which TLS
// cipher suites a connection negotiates, has no symbol of its own, so the
// CBOM names the algorithm without it.
//
// A package of a cryptography module that the table does not classify fails
// the CBOM, which would otherwise be wrong without saying so, and a test fails
// when a Go release adds one.
package cbom

import (
	"cmp"
	"debug/buildinfo"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"

	cdx "github.com/CycloneDX/cyclonedx-go"
)

// SpecVersion is the CycloneDX version of the CBOMs, the first with
// cryptographic assets.
const SpecVersion = cdx.SpecVersion1_6

// stdlib is the name SBOMs give Go's standard library as a module.
const stdlib = "stdlib"

// BOM returns a CBOM of a Go ELF executable. Its metadata names the
// executable's main package; its components are the cryptographic assets the
// executable can reach and the modules that provide them. It fails on a
// package of a cryptography module the table does not classify, since a CBOM
// that left it out would be wrong without saying so.
func BOM(r io.ReaderAt) (*cdx.BOM, error) {
	f, err := elf.NewFile(r)
	if err != nil {
		return nil, fmt.Errorf("read the executable: %w", err)
	}

	info, err := buildinfo.Read(r)
	if err != nil {
		return nil, fmt.Errorf("read the executable's build information: %w", err)
	}

	names, err := functions(f)
	if err != nil {
		return nil, err
	}

	found, err := assets(names)
	if err != nil {
		return nil, err
	}

	bom := &cdx.BOM{
		JSONSchema:  "http://cyclonedx.org/schema/bom-1.6.schema.json",
		BOMFormat:   cdx.BOMFormat,
		SpecVersion: SpecVersion,
		Version:     1,
	}
	bom.Metadata = &cdx.Metadata{Component: &cdx.Component{
		Type:    cdx.ComponentTypeApplication,
		BOMRef:  "pkg:golang/" + info.Path,
		Name:    info.Path,
		Version: info.Main.Version,
	}}
	platform := platformOf(f)
	provides := map[string][]string{}
	modules := map[string]cdx.Component{}

	components := make([]cdx.Component, 0, len(found))
	for _, name := range slices.Sorted(maps.Keys(found)) {
		impl := found[name]
		c := impl.asset.component(platform)
		components = append(components, c)

		for _, p := range impl.pkgs {
			m := moduleOf(info, p)

			modules[m.BOMRef] = m
			if !slices.Contains(provides[m.BOMRef], c.BOMRef) {
				provides[m.BOMRef] = append(provides[m.BOMRef], c.BOMRef)
			}
		}
	}

	for _, ref := range slices.Sorted(maps.Keys(modules)) {
		components = append(components, modules[ref])
	}

	slices.SortStableFunc(components, func(a, b cdx.Component) int {
		return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.BOMRef, b.BOMRef))
	})

	deps := make([]cdx.Dependency, 0, len(provides))
	for _, ref := range slices.Sorted(maps.Keys(provides)) {
		refs := slices.Sorted(slices.Values(provides[ref]))
		deps = append(deps, cdx.Dependency{Ref: ref, Provides: &refs})
	}

	bom.Components = &components
	bom.Dependencies = &deps

	return bom, nil
}

// Write writes bom, which BOM returned, as indented CycloneDX JSON. It does not
// convert bom to its SpecVersion, as the encoder's EncodeVersion would: that
// conversion in cyclonedx-go v0.12.0 knows no cryptographic-asset component
// type, and so rewrites every one to application.
func Write(w io.Writer, bom *cdx.BOM) error {
	err := cdx.NewBOMEncoder(w, cdx.BOMFileFormatJSON).SetPretty(true).Encode(bom)
	if err != nil {
		return fmt.Errorf("write the BOM: %w", err)
	}

	return nil
}

// implemented is an asset and the import paths of the packages that implement
// it, as the binary names them.
type implemented struct {
	asset asset
	pkgs  []string
}

// assets returns the assets the functions names can reach, by name.
func assets(names []string) (map[string]*implemented, error) {
	byPkg := map[string][]symbol{}

	for _, n := range names {
		s, ok := parse(n)
		if !ok || s.isInit() || !inRoots(strings.TrimPrefix(s.pkg, "vendor/")) {
			continue
		}

		byPkg[s.pkg] = append(byPkg[s.pkg], s)
	}

	found := map[string]*implemented{}

	var unclassified []string

	for _, p := range slices.Sorted(maps.Keys(byPkg)) {
		rs := rulesFor(strings.TrimPrefix(p, "vendor/"))
		if len(rs) == 0 {
			unclassified = append(unclassified, p)

			continue
		}

		for _, a := range apply(rs, byPkg[p]) {
			impl, ok := found[a.name]
			if !ok {
				impl = &implemented{asset: *a}
				found[a.name] = impl
			}

			if !slices.Contains(impl.pkgs, p) {
				impl.pkgs = append(impl.pkgs, p)
			}
		}
	}

	if len(unclassified) > 0 {
		return nil, fmt.Errorf("the executable links cryptography packages no rule classifies: %s",
			strings.Join(unclassified, ", "))
	}

	return found, nil
}

// rulesFor returns the rules of the package at path.
func rulesFor(path string) []rule {
	var rs []rule

	for _, r := range rules {
		if r.pkg == path {
			rs = append(rs, r)
		}
	}

	return rs
}

// apply returns the assets of the rules rs, all of one package, that apply to
// syms, the package's functions in a binary.
func apply(rs []rule, syms []symbol) []*asset {
	var out []*asset

	matched := false

	for i := range rs {
		r := &rs[i]
		if r.fallback {
			continue
		}

		if r.symbol == "" && r.typeArg == "" {
			out = appendAssets(out, r)

			continue
		}

		if slices.ContainsFunc(syms, r.matches) {
			matched = true
			out = appendAssets(out, r)
		}
	}

	if !matched {
		for i := range rs {
			if rs[i].fallback {
				out = appendAssets(out, &rs[i])
			}
		}
	}

	return out
}

// appendAssets appends the assets of r to out.
func appendAssets(out []*asset, r *rule) []*asset {
	for i := range r.assets {
		out = append(out, &r.assets[i])
	}

	return out
}

// nonRef matches what a BOM reference leaves out of an asset's name.
var nonRef = regexp.MustCompile(`[^a-z0-9.]+`)

// component returns a as a CycloneDX component, implemented in software for
// platform.
func (a *asset) component(platform cdx.ImplementationPlatform) cdx.Component {
	props := &cdx.CryptoProperties{OID: a.oid}

	kind := "algorithm"
	if a.protocol != "" {
		kind = "protocol"
		props.AssetType = cdx.CryptoAssetTypeProtocol
		props.ProtocolProperties = &cdx.CryptoProtocolProperties{
			Type:    a.protocol,
			Version: a.version,
		}
	} else {
		props.AssetType = cdx.CryptoAssetTypeAlgorithm
		props.AlgorithmProperties = &cdx.CryptoAlgorithmProperties{
			Primitive:              a.primitive,
			ParameterSetIdentifier: a.params,
			Curve:                  a.curve,
			Mode:                   a.mode,
			ExecutionEnvironment:   cdx.CryptoExecutionEnvironmentSoftwarePlainRAM,
			ImplementationPlatform: platform,
		}
	}

	slug := strings.Trim(nonRef.ReplaceAllString(strings.ToLower(a.name), "-"), "-")

	return cdx.Component{
		Type:             cdx.ComponentTypeCryptographicAsset,
		BOMRef:           "crypto/" + kind + "/" + slug,
		Name:             a.name,
		CryptoProperties: props,
	}
}

// moduleOf returns the module that provides the package at path, which the
// binary info was read from links: the standard library, vendored packages
// included, or the dependency whose path is the longest prefix of path.
func moduleOf(info *buildinfo.BuildInfo, path string) cdx.Component {
	first, _, _ := strings.Cut(path, "/")
	if first == "vendor" || !strings.Contains(first, ".") {
		v := strings.TrimPrefix(info.GoVersion, "go")

		return library(stdlib, v)
	}

	var best *debug.Module

	for _, d := range info.Deps {
		within := path == d.Path || strings.HasPrefix(path, d.Path+"/")
		if within && (best == nil || len(d.Path) > len(best.Path)) {
			best = d
		}
	}

	if best == nil {
		return library(path, "")
	}

	if best.Replace != nil {
		return library(best.Path, best.Replace.Version)
	}

	return library(best.Path, best.Version)
}

// library returns the Go module at path and version as a component, named by
// its package URL, as SBOMs name Go modules.
func library(path, version string) cdx.Component {
	purl := "pkg:golang/" + path
	if version != "" {
		purl += "@" + version
	}

	return cdx.Component{
		Type:       cdx.ComponentTypeLibrary,
		BOMRef:     purl,
		Name:       path,
		Version:    version,
		PackageURL: purl,
	}
}

// platforms are the instruction sets Go builds for that CycloneDX names, by
// ELF machine. A 64-bit ARM Go binary needs no more than ARMv8-A.
var platforms = map[elf.Machine]cdx.ImplementationPlatform{
	elf.EM_X86_64:  cdx.ImplementationPlatformX86_64,
	elf.EM_386:     cdx.ImplementationPlatformX86_32,
	elf.EM_AARCH64: cdx.ImplementationPlatformARMv8A,
	elf.EM_S390:    cdx.ImplementationPlatformS390x,
}

// platformOf returns the instruction set an executable is built for.
func platformOf(f *elf.File) cdx.ImplementationPlatform {
	if f.Machine == elf.EM_PPC64 {
		if f.ByteOrder == binary.LittleEndian {
			return cdx.ImplementationPlatformPPC64LE
		}

		return cdx.ImplementationPlatformPPC64
	}

	if p, ok := platforms[f.Machine]; ok {
		return p
	}

	return cdx.ImplementationPlatformUnknown
}

// errNotGo is returned for an executable without Go's symbol table.
var errNotGo = errors.New("not a Go executable: it has no .gopclntab or no .text section")
