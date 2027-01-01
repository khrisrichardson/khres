// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	apko "chainguard.dev/apko/pkg/apk/apk"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/prebuilt"
	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vulnjson"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/collection"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/vuln-validate/internal/dagger"
	"dagger/vuln-validate/internal/dagger/clients/govulncheck"
	"dagger/vuln-validate/internal/dagger/clients/wolfi"
)

// binariesFiles is what the check of each package reads: the files that pin it,
// any OpenVEX documents, which accept vulnerabilities, and the vulnerability
// database, which changes with no change here unless the caller pins one.
var binariesFiles = declaration.Files{
	Collection: prebuilt.Packages,
	Inputs:     []string{vex.OptionalDocuments},
	Network:    true,
}

// Binaries returns the packages whose prebuilt binaries the workspace pins,
// each checked by a check of its own: every Wolfi package a YAML or Go file
// pins, and every file of a GitHub release one pins.
func (v *VulnValidate) Binaries(
	ctx context.Context, ws *dagger.Workspace,
) (*PrebuiltPackages, error) {
	purls, root, err := collection.Root(ctx, ws, binariesFiles)
	if err != nil {
		return nil, err
	}

	packages, err := prebuiltPackages(ctx, treedirectory.Tree{Directory: root})
	if err != nil {
		return nil, err
	}

	pins, err := json.Marshal(packages)
	if err != nil {
		return nil, fmt.Errorf("write the pins: %w", err)
	}

	acc, err := readAccepted(ctx, root)
	if err != nil {
		return nil, err
	}

	statements, err := json.Marshal(aboutBinaries(acc))
	if err != nil {
		return nil, fmt.Errorf("write the statements: %w", err)
	}

	return &PrebuiltPackages{
		Purls: purls, Pins: string(pins), Statements: string(statements),
		Database: v.Database,
	}, nil
}

// PrebuiltPackages are the packages whose prebuilt binaries the workspace
// pins, keyed by Package URL, without a version.
// +collection
type PrebuiltPackages struct {
	// Purls are the packages' Package URLs.
	// +keys
	Purls []string
	// Pins holds what the workspace pins of each package, by its Package URL,
	// as JSON.
	Pins string
	// Statements holds what the workspace's OpenVEX documents accept of any
	// binary, as JSON.
	Statements string
	// Database is the vulnerability database the caller gives, if any.
	Database *dagger.Directory
}

// PrebuiltPackage returns the package purl names. It holds values alone, not
// the files they are read from, so its check depends on nothing but this
// package's pins, the statements and the database, if one is given. Another pin
// moving leaves its scan cached.
// +get
func (p *PrebuiltPackages) PrebuiltPackage(purl string) (*PrebuiltPackage, error) {
	var packages map[string][]string
	if err := json.Unmarshal([]byte(p.Pins), &packages); err != nil {
		return nil, fmt.Errorf("read the pins: %w", err)
	}

	pinned, ok := packages[purl]
	if !ok {
		return nil, fmt.Errorf("no prebuilt package is pinned as %s", purl)
	}

	return &PrebuiltPackage{
		Purl: purl, Pinned: pinned, Statements: p.Statements, Database: p.Database,
	}, nil
}

// PrebuiltPackage is one package whose prebuilt binaries the workspace pins.
type PrebuiltPackage struct {
	// Purl is the package's Package URL, without a version.
	Purl string
	// Pinned is what the workspace pins of it: a Wolfi package as name=version,
	// and a release's file as its URL and digest, url@sha256:digest.
	Pinned []string
	// Statements holds what the workspace's OpenVEX documents accept of any
	// binary, as JSON.
	Statements string
	// Database is the vulnerability database the caller gives, if any.
	Database *dagger.Directory
}

// Vulnerabilities fails when a binary of the package reaches a known, unaccepted vulnerability.
//
// It fails too when the package could not be installed or scanned.
//
// Each Go binary in the package was built with whatever Go and dependencies its
// packager chose, so govulncheck -mode binary reads each one: its symbol table
// shows which vulnerable functions it can reach. A vulnerability with a fix in a
// tagged release fails: the binary must be updated or built here instead. One
// that only an untagged commit fixes can be accepted by an OpenVEX statement of
// the workspace that the binary, as pkg:generic/<name>, is not_affected, with
// why. An accepted one fails once a tagged release fixes it. A statement that no
// binary needs any more is accepted-binaries' to find, since only every
// package's result tells it.
//
// Its receipt examines the package at each version pinned, and each Go binary
// in it, as pkg:generic/<name>, and finds each vulnerability a binary reaches
// that fails. A package with no Go binary has none to find.
// +check
// +cache="24h"
func (p *PrebuiltPackage) Vulnerabilities(ctx context.Context) error {
	pinned, pinnedErr := govulncheck.New().Pinned(ctx)
	run := outcome.NewRun("govulncheck", pinned)

	return receipt(ctx, run, pinnedErr, func(run *sarif.Run) error {
		var acc []accepted
		if err := json.Unmarshal([]byte(p.Statements), &acc); err != nil {
			return fmt.Errorf("read the statements: %w", err)
		}

		scanned, found, err := scanPinned(ctx, p.Database, p.Pinned)
		if err != nil {
			return err
		}

		// The scan names each binary before govulncheck reads it, which does not
		// say what it read.
		for _, pin := range p.Pinned {
			outcome.Given(run, outcome.KindPackage, pinnedName(pin))
		}

		giveBinaries(run, scanned)
		judgePinned(run, reached(found, acc))

		return nil
	})
}

// acceptedBinariesFiles is what AcceptedBinaries reads: what the check of every
// package does, but the OpenVEX documents are what it examines, so it needs one.
var acceptedBinariesFiles = declaration.Files{
	Inputs:  []string{prebuilt.Packages, vex.Documents},
	Network: true,
}

// AcceptedBinaries fails when a statement accepts for a binary what no pinned one reaches.
//
// It fails too when a statement about a binary gives no reason, and when any
// package could not be scanned, since what that one reaches is then unknown.
//
// It reads the same scans the check of each package in binaries does, all of
// them, since a statement names a binary and not the package it is from. So the
// statements never outlive their findings: vuln-transform/accepted drops one
// that has, from a document that names it as its tooling. What another document
// says of a binary that nothing pins, such as a project's own, isn't judged.
//
// Its receipt examines each Go binary scanned, as pkg:generic/<name>, and finds
// each statement that accepts what no binary reaches or gives no reason.
// +check
// +cache="24h"
func (v *VulnValidate) AcceptedBinaries(ctx context.Context, ws *dagger.Workspace) error {
	pinned, pinnedErr := govulncheck.New().Pinned(ctx)
	run := outcome.NewRun("govulncheck", pinned)

	return receipt(ctx, run, pinnedErr, func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, acceptedBinariesFiles)
		if err != nil {
			return err
		}

		acc, err := readAccepted(ctx, src)
		if err != nil {
			return err
		}

		scanned, found, err := binaryFindings(ctx, v.Database, treedirectory.Tree{Directory: src})
		if err != nil {
			return err
		}

		giveBinaries(run, scanned)
		judgePinned(run, outlived(found, answerable(aboutBinaries(acc))))

		return nil
	})
}

// giveBinaries lists in run each binary scanned holds, as given.
func giveBinaries(run *sarif.Run, scanned []string) {
	for _, bin := range scanned {
		outcome.Given(run, outcome.KindPackage, binaryProduct(bin))
	}
}

// aboutBinaries returns those of all that accept what a binary reaches.
func aboutBinaries(all []accepted) []accepted {
	return slices.DeleteFunc(slices.Clone(all), func(a accepted) bool { return a.Binary == "" })
}

// prebuiltPackages returns what src pins of each package with prebuilt
// binaries, by its Package URL, as PrebuiltPackage's Pinned holds it.
func prebuiltPackages(ctx context.Context, src tree.Tree) (map[string][]string, error) {
	found, err := prebuilt.Find(ctx, src)
	if err != nil {
		return nil, err
	}

	packages := make(map[string][]string, len(found))

	for purl, p := range found {
		pinned := slices.Clone(p.Wolfi)
		for i := range p.Assets {
			pinned = append(pinned, p.Assets[i].URL()+"@"+p.Assets[i].Digest)
		}

		packages[purl] = pinned
	}

	return packages, nil
}

// scansAtOnce is how many packages are scanned at a time: each scan is a
// process of its own, and a large binary's takes a core and a gigabyte or so.
const scansAtOnce = 4

// binaryFindings returns each Go binary govulncheck scanned among the prebuilt
// binaries src pins, by name, and what it finds each reaching, as scanPinned
// does with database. Where src pins none it finds nothing, and runs no scan.
func binaryFindings(
	ctx context.Context, database *dagger.Directory, src tree.Tree,
) ([]string, []finding, error) {
	packages, err := prebuiltPackages(ctx, src)
	if err != nil || len(packages) == 0 {
		return nil, nil, err
	}

	var pinned []string
	for _, purl := range slices.Sorted(maps.Keys(packages)) {
		pinned = append(pinned, packages[purl]...)
	}

	return scanPinned(ctx, database, pinned)
}

// scanPinned returns each Go binary govulncheck scanned in what pinned names,
// each as PrebuiltPackage's Pinned holds it, by name, sorted, and what it finds
// each reaching, one finding per pin, binary and vulnerability, so a package
// pinned at two versions has what each of them reaches. It scans with database,
// or asks vuln.go.dev when that is nil.
func scanPinned(
	ctx context.Context, database *dagger.Directory, pinned []string,
) ([]string, []finding, error) {
	ctr, args, err := withDatabase(ctx, govulncheck.New().Ctr(), database, time.Now())
	if err != nil {
		return nil, nil, err
	}

	outputs := make([]string, len(pinned))

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(scansAtOnce)

	for i, pin := range pinned {
		g.Go(func() error {
			t, err := targetOf(gctx, pin)
			if err != nil {
				return err
			}

			outputs[i], err = scanTarget(gctx, ctr, args, t)
			if err != nil {
				return fmt.Errorf("scan %s: %w", pin, err)
			}

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, nil, err
	}

	var (
		scanned []string
		found   []finding
	)

	for i, pin := range pinned {
		bins, fs, err := sections(outputs[i])
		if err != nil {
			return nil, nil, fmt.Errorf("scan %s: %w", pin, err)
		}

		for j := range fs {
			fs[j].pin = pin
		}

		scanned = append(scanned, bins...)
		found = append(found, fs...)
	}

	slices.Sort(scanned)

	return slices.Compact(scanned), dedupe(found), nil
}

// scanTarget returns what scan prints of t. ctr runs govulncheck with args.
func scanTarget(
	ctx context.Context, ctr *core.Container, args []string, t target,
) (string, error) {
	return t.mounted(ctr).
		WithExec(append([]string{"sh", "-c", scan, "scan"}, args...)).
		Stdout(ctx)
}

// scan runs govulncheck on every Go binary among the listed paths, under a ### line
// naming the binary, so one exec reads a whole package. go version names the Go that
// built a Go binary, and exits zero on any other file too, so its output tells them
// apart. It fails only when govulncheck does: a file that is no Go binary, such as a
// signature bundle or git's own executables, is skipped. The script's arguments are
// passed to govulncheck.
const scan = `while read -r p; do
  f="/target/$p"
  [ -f "$f" ] && [ -x "$f" ] || continue
  case "$(go version "$f" 2>/dev/null)" in "$f: go"*) ;; *) continue ;; esac
  echo "### ${f##*/}"
  govulncheck "$@" -mode binary -format json "$f" || exit 1
done < /target.list
exit 0`

// pinnedName names what pin installs in a receipt: a Wolfi package by its
// Package URL, and a release's file by its URL.
func pinnedName(pin string) string {
	if address, _, ok := strings.Cut(pin, "@sha256:"); ok {
		return address
	}

	name, version, _ := strings.Cut(pin, "=")

	return wolfiPURL(name, version)
}

// target is what a pin installs: a root to mount, and the paths in it that are
// its files.
type target struct {
	root  *dagger.Directory
	paths []string
}

// mounted returns ctr with t's root at /target, and its paths in /target.list, one to a
// line.
func (t *target) mounted(ctr *core.Container) *core.Container {
	return ctr.
		WithMountedDirectory("/target", t.root).
		WithNewFile("/target.list", strings.Join(t.paths, "\n")+"\n")
}

// targetOf returns what pin installs, as PrebuiltPackage's Pinned holds it.
func targetOf(ctx context.Context, pin string) (target, error) {
	if address, digest, ok := strings.Cut(pin, "@sha256:"); ok {
		name := path.Base(address)
		file := core.HTTP(address, dagger.HTTPOpts{Checksum: "sha256:" + digest, Permissions: 0o755})

		return target{
			root:  core.NewDirectory().WithFile(name, file),
			paths: []string{name},
		}, nil
	}

	ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: []string{pin}})

	db, err := ctr.File(installedDB).Contents(ctx)
	if err != nil {
		return target{}, fmt.Errorf("install %s: %w", pin, err)
	}

	name, _, _ := strings.Cut(pin, "=")

	paths, err := packageFiles(db, name)
	if err != nil {
		return target{}, fmt.Errorf("list the files of %s: %w", pin, err)
	}

	return target{root: ctr.Rootfs(), paths: paths}, nil
}

// installedDB is apk's database of the packages installed in an image.
const installedDB = "/lib/apk/db/installed"

// packageFiles returns the paths of the files the package name installs, from
// the root without its slash, as db, apk's installed database, lists them,
// read with apko's parser.
func packageFiles(db, name string) ([]string, error) {
	installed, err := apko.ParseInstalled(strings.NewReader(db))
	if err != nil {
		return nil, fmt.Errorf("read the installed database: %w", err)
	}

	i := slices.IndexFunc(installed, func(p *apko.InstalledPackage) bool { return p.Name == name })
	if i < 0 {
		return nil, fmt.Errorf("%s is not installed", name)
	}

	var paths []string

	for j := range installed[i].Files {
		if f := &installed[i].Files[j]; f.Typeflag != tar.TypeDir {
			paths = append(paths, f.Name)
		}
	}

	return paths, nil
}

// section is one binary the scan read, and the JSON stream govulncheck wrote of it.
type section struct{ binary, stream string }

// split returns the ### sections of the scan's output, in its order.
func split(out string) []section {
	parts := strings.Split("\n"+out, "\n### ")[1:]
	scanned := make([]section, len(parts))

	for i, part := range parts {
		scanned[i].binary, scanned[i].stream, _ = strings.Cut(part, "\n")
	}

	return scanned
}

// sections returns the binary each ### section of the scan's output names, and
// their findings.
func sections(out string) ([]string, []finding, error) {
	var (
		names []string
		found []finding
	)

	for _, s := range split(out) {
		fs, err := findings(s.binary, strings.NewReader(s.stream))
		if err != nil {
			return nil, nil, err
		}

		names = append(names, s.binary)
		found = append(found, fs...)
	}

	return names, found, nil
}

// dedupe keeps one finding per binary, vulnerability and pin, fixed when any
// copy is.
func dedupe(found []finding) []finding {
	byKey := map[string]finding{}

	for _, f := range found {
		k := acceptance(f.binary, f.id) + " " + f.pin
		if prev, ok := byKey[k]; ok {
			f.fixed = f.fixed || prev.fixed
		}

		byKey[k] = f
	}

	out := make([]finding, 0, len(byKey))
	for _, k := range slices.Sorted(maps.Keys(byKey)) {
		out = append(out, byKey[k])
	}

	return out
}

// finding is a vulnerability a binary reaches, whether a tagged release fixes
// it, and the pin the binary came from, as PrebuiltPackage's Pinned holds it. It is unknown
// when the scan does not tell whether the binary reaches it.
type finding struct {
	binary, id string
	fixed      bool
	pin        string
	unknown    bool
}

// says returns that f's binary reaches it, or may.
func (f *finding) says() string {
	if f.unknown {
		return "may reach " + f.id + " (its advisory names no package, so the scan cannot tell)"
	}

	return "reaches " + f.id
}

// acceptedBy reports whether a accepts what f found, at the version its pin installs.
func (f *finding) acceptedBy(a *accepted) bool {
	return a.Binary == f.binary && a.ID == f.id && a.at(pinnedVersions(f.pin)...)
}

// version returns the version of its own that f's pin installs, without the number of a Wolfi
// package's build or the directory of a release's tag, or "" when the pin says none.
func (f *finding) version() string {
	versions := pinnedVersions(f.pin)
	if len(versions) == 0 {
		return ""
	}

	return versions[len(versions)-1]
}

// pinnedVersions returns the ways to write the version pin installs, as PrebuiltPackage's
// Pinned holds it: a Wolfi package's with and without its build's number, and the tag of the
// release that a file is of, with and without a directory before it, as tool/v1.2.3 has.
func pinnedVersions(pin string) []string {
	if address, _, ok := strings.Cut(pin, "@sha256:"); ok {
		_, after, _ := strings.Cut(address, "/releases/download/")

		tag, err := url.PathUnescape(path.Dir(after))
		if err != nil || tag == "." {
			return nil
		}

		return []string{tag, path.Base(tag)}
	}

	_, version, ok := strings.Cut(pin, "=")
	if !ok {
		return nil
	}

	upstream := version
	if i := strings.LastIndex(version, "-r"); i > 0 {
		upstream = version[:i]
	}

	return []string{version, upstream}
}

// findings returns the vulnerabilities govulncheck's JSON stream reports bin reaching:
// those with a vulnerable function in the binary, not only an imported module or
// package, and those it may reach, for all that govulncheck can tell. One is fixed when
// some finding of it names a tagged fix.
func findings(bin string, stream io.Reader) ([]finding, error) {
	found, err := vulnjson.Findings(stream)
	if err != nil {
		return nil, err
	}

	byID := map[string]*finding{}

	for _, f := range found {
		if !f.Reached() && !f.Unknown() {
			continue
		}

		v, ok := byID[f.OSV]
		if !ok {
			v = &finding{binary: bin, id: f.OSV, unknown: true}
			byID[f.OSV] = v
		}

		v.unknown = v.unknown && f.Unknown()
		v.fixed = v.fixed || f.Tagged()
	}

	out := make([]finding, 0, len(byID))
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		out = append(out, *byID[id])
	}

	return out, nil
}

// acceptance keys what a statement accepts of a binary, and what a binary
// reaches.
func acceptance(bin, id string) string { return bin + " " + id }

// reached returns a result for every finding that no statement of acc accepts,
// and every accepted one a tagged release now fixes, each naming the pin its
// binary came from.
func reached(found []finding, acc []accepted) []result {
	var out []result

	for _, f := range found {
		at := binaryProduct(f.binary)

		from := f.binary
		if f.pin != "" {
			from = f.binary + ", from " + f.pin + ","
		}

		var in string

		by := slices.IndexFunc(acc, func(a accepted) bool { return f.acceptedBy(&a) })

		ok := by >= 0
		if ok {
			in = acc[by].File
		}

		switch {
		case f.fixed && ok:
			out = append(out, result{at, ruleBinaryFixed, fmt.Sprintf(
				"%s %s, accepted in %s, but a tagged release now fixes it: update the binary "+
					"or build it here, and drop the statement", from, f.says(), in)})
		case f.fixed:
			out = append(out, result{at, ruleBinaryFixed, fmt.Sprintf(
				"%s %s, which a tagged release fixes: update the binary or build it here",
				from, f.says())})
		case !ok:
			out = append(out, result{at, ruleBinaryUnaccepted, fmt.Sprintf(
				"%s %s, which no tagged release fixes: accept it with an OpenVEX statement "+
					"that %s is not_affected, and why", from, f.says(), acceptable(at, f.version()))})
		}
	}

	return out
}

// outlived returns a result for every statement of acc, each about a binary,
// that gives no reason, and every one that accepts what no finding has.
func outlived(found []finding, acc []accepted) []result {
	var out []result

	for i := range acc {
		a := &acc[i]
		if strings.TrimSpace(a.Reason) == "" {
			out = append(out, result{
				a.File, ruleAcceptanceUnreasoned,
				fmt.Sprintf("%s %s has no reason", a.titled(), a.ID),
			})
		}

		if !slices.ContainsFunc(found, func(f finding) bool { return f.acceptedBy(a) }) {
			out = append(out, result{
				a.File, ruleAcceptanceOutlives,
				fmt.Sprintf("%s no longer reaches %s; drop the statement", a.titled(), a.ID),
			})
		}
	}

	return out
}
