// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"archive/tar"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	apko "chainguard.dev/apko/pkg/apk/apk"

	"dagger.io/dagger/core"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vulnjson"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/directory"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"

	release "github.com/khrisrichardson/khres/modules/cli/cli/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/vuln-validate/internal/dagger"
	"dagger/vuln-validate/internal/dagger/clients/govulncheck"
	"dagger/vuln-validate/internal/dagger/clients/wolfi"
)

// binariesFiles is what Binaries reads: the OpenVEX documents that accept
// vulnerabilities, the pins that name the binaries, and the vulnerability
// database, which changes with no change here.
var binariesFiles = declaration.Files{
	Inputs:  []string{vex.Documents, khrespins.Files},
	Network: true,
}

// Binaries fails when a pinned prebuilt binary reaches a known, unaccepted vulnerability.
//
// It finds the binaries from the pins themselves: every Go binary in every Wolfi package a
// YAML file pins, and every GitHub release asset one pins. Each was built with whatever Go
// and dependencies its packager chose, so govulncheck -mode binary reads each one: its
// symbol table shows which vulnerable functions it can reach. A vulnerability with a fix
// in a tagged release fails: the binary must be updated or built here instead. One that
// only an untagged commit fixes can be accepted by an OpenVEX statement of the workspace
// that the binary, as pkg:generic/<name>, is not_affected, with why. An accepted one
// fails once a tagged release fixes it, or once no binary reaches it, until
// vuln-transform/accepted drops it, so the statements never outlive their findings.
//
// Its receipt examines each Go binary it scanned, as pkg:generic/<name>, and
// finds each vulnerability a binary reaches that fails, and each statement
// that accepts what no binary reaches or gives no reason.
// +check
// +cache="24h"
func (*VulnValidate) Binaries(ctx context.Context, ws *dagger.Workspace) error {
	pinned, pinnedErr := govulncheck.New().Pinned(ctx)
	run := outcome.NewRun("govulncheck", pinned)

	return receipt(ctx, run, pinnedErr, func(run *sarif.Run) error {
		src, err := directory.Resolved(ctx, ws, binariesFiles)
		if err != nil {
			return err
		}

		acc, err := readAccepted(ctx, src)
		if err != nil {
			return err
		}

		scanned, found, err := binaryFindings(ctx, src)
		if err != nil {
			return err
		}

		examined := make([]string, 0, len(scanned))
		for _, bin := range slices.Sorted(maps.Keys(scanned)) {
			examined = append(examined, binaryProduct(bin))
		}

		// The scan names each binary before govulncheck reads it, which does not
		// say what it read.
		outcome.Given(run, outcome.KindPackage, examined...)
		judgePinned(run, verdict(found, acc, scanned))

		return nil
	})
}

// binaryFindings returns each Go binary govulncheck scanned among the prebuilt
// binaries src pins, with the pin it came from, and what it finds each
// reaching, one finding per binary and vulnerability.
func binaryFindings(
	ctx context.Context, src *dagger.Directory,
) (map[string]string, []finding, error) {
	targets, err := pinnedTargets(ctx, src)
	if err != nil {
		return nil, nil, err
	}

	if len(targets) == 0 {
		return nil, nil, errors.New(
			"no Wolfi package or release asset is pinned; the search must be wrong")
	}

	scanner := govulncheck.New().Ctr()
	scanned := map[string]string{}

	var found []finding

	for _, t := range targets {
		out, err := scanner.
			WithMountedDirectory("/target", t.root).
			WithNewFile("/target.list", strings.Join(t.paths, "\n")+"\n").
			WithExec([]string{"sh", "-c", scan}).
			Stdout(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("scan %s: %w", t.name, err)
		}

		bins, fs, err := sections(out)
		if err != nil {
			return nil, nil, fmt.Errorf("scan %s: %w", t.name, err)
		}

		for _, bin := range bins {
			scanned[bin] = t.name
		}

		found = append(found, fs...)
	}

	return scanned, dedupe(found), nil
}

// scan runs govulncheck on every Go binary among the listed paths, under a ### line
// naming the binary, so one exec reads a whole package. go version names the Go that
// built a Go binary, and exits zero on any other file too, so its output tells them
// apart. It fails only when govulncheck does: a file that is no Go binary, such as a
// signature bundle or git's own executables, is skipped.
const scan = `while read -r p; do
  f="/target/$p"
  [ -f "$f" ] && [ -x "$f" ] || continue
  case "$(go version "$f" 2>/dev/null)" in "$f: go"*) ;; *) continue ;; esac
  echo "### ${f##*/}"
  govulncheck -mode binary -format json "$f" || exit 1
done < /target.list
exit 0`

// target is a pinned Wolfi package or release asset: a root to mount, and the paths in
// it that are its files.
type target struct {
	name  string
	root  *dagger.Directory
	paths []string
}

// pinnedTargets returns every Wolfi package and GitHub release asset the workspace pins,
// once each, as the pin transformers read them.
func pinnedTargets(ctx context.Context, src *dagger.Directory) ([]target, error) {
	pins, err := khrespins.Read(ctx, treedirectory.Tree{Directory: src})
	if err != nil {
		return nil, err
	}

	packages, pinned := map[string]string{}, map[string]string{}

	for i := range pins {
		p := &pins[i]
		if wolfios.IsSetter(p.Setter) {
			name, perr := wolfios.Package(p.Setter)
			if perr != nil {
				return nil, perr
			}

			packages[name+"="+p.Pinned()] = name

			continue
		}

		pinned[p.Setter] = p.Pinned()
	}
	// The bare setter pins tag@digest; its suffixed forms pin less, and add
	// nothing to scan but the file name a pattern matched.
	released, err := release.PinnedAssets(pinned)
	if err != nil {
		return nil, err
	}

	assets := map[string]release.Asset{}
	for _, a := range released {
		assets[a.URL()] = a
	}

	targets := make([]target, 0, len(packages)+len(assets))
	for _, pin := range slices.Sorted(maps.Keys(packages)) {
		ctr := wolfi.New().Container(wolfi.WolfiContainerOpts{Packages: []string{pin}})

		db, err := ctr.File(installedDB).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("install %s: %w", pin, err)
		}

		paths, err := packageFiles(db, packages[pin])
		if err != nil {
			return nil, fmt.Errorf("list the files of %s: %w", pin, err)
		}

		targets = append(targets, target{name: pin, root: ctr.Rootfs(), paths: paths})
	}

	for _, url := range slices.Sorted(maps.Keys(assets)) {
		a := assets[url]
		file := core.HTTP(url, dagger.HTTPOpts{Checksum: a.Digest, Permissions: 0o755})
		targets = append(targets, target{
			name:  url,
			root:  core.NewDirectory().WithFile(a.Name, file),
			paths: []string{a.Name},
		})
	}

	return targets, nil
}

// installedDB is apk's database of the packages installed in an image.
const installedDB = "/lib/apk/db/installed"

// packageFiles returns the paths of the files the package name installs, from
// the root without its slash, as db, apk's installed database, lists them,
// read with apko's parser.
func packageFiles(db, name string) ([]string, error) {
	installed, err := apko.ParseInstalled(strings.NewReader(db))
	if err != nil {
		return nil, err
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

// sections returns the binary each ### section of the scan's output names, and
// their findings.
func sections(out string) ([]string, []finding, error) {
	var (
		names []string
		found []finding
		name  string
		body  strings.Builder
	)

	flush := func() error {
		if name == "" {
			return nil
		}

		fs, err := findings(name, strings.NewReader(body.String()))
		found = append(found, fs...)

		body.Reset()

		return err
	}
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(nil, len(out)+1)

	for sc.Scan() {
		if n, ok := strings.CutPrefix(sc.Text(), "### "); ok {
			if err := flush(); err != nil {
				return nil, nil, err
			}

			name = n
			names = append(names, n)

			continue
		}

		body.WriteString(sc.Text() + "\n")
	}

	if err := flush(); err != nil {
		return nil, nil, err
	}

	return names, found, sc.Err()
}

// dedupe keeps one finding per binary and vulnerability, fixed when any copy is.
func dedupe(found []finding) []finding {
	byKey := map[string]finding{}

	for _, f := range found {
		k := f.binary + " " + f.id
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

// finding is a vulnerability a binary reaches, and whether a tagged release fixes it.
type finding struct {
	binary, id string
	fixed      bool
}

// findings returns the vulnerabilities govulncheck's JSON stream reports bin reaching:
// those with a vulnerable function in the binary, not only an imported module or
// package. One is fixed when some finding of it names a tagged fix.
func findings(bin string, stream io.Reader) ([]finding, error) {
	found, err := vulnjson.Findings(stream)
	if err != nil {
		return nil, err
	}

	byID := map[string]*finding{}

	for _, f := range found {
		if !f.Reached() {
			continue
		}

		v, ok := byID[f.OSV]
		if !ok {
			v = &finding{binary: bin, id: f.OSV}
			byID[f.OSV] = v
		}

		v.fixed = v.fixed || f.Tagged()
	}

	out := make([]finding, 0, len(byID))
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		out = append(out, *byID[id])
	}

	return out, nil
}

// verdict returns a result for every finding that is not accepted, every
// accepted finding a tagged release now fixes, every accepted entry no finding
// matches, and every entry with no reason. scanned names the pin each binary
// came from.
func verdict(found []finding, all []accepted, scanned map[string]string) []result {
	key := func(bin, id string) string { return bin + " " + id }
	acc := slices.DeleteFunc(slices.Clone(all), func(a accepted) bool { return a.Binary == "" })
	listed := map[string]accepted{}

	var out []result

	for _, a := range acc {
		if strings.TrimSpace(a.Reason) == "" {
			out = append(out, result{
				a.File, ruleAcceptanceUnreasoned,
				fmt.Sprintf("%s %s has no reason", a.Binary, a.ID),
			})
		}

		listed[key(a.Binary, a.ID)] = a
	}

	seen := map[string]bool{}

	for _, f := range found {
		k := key(f.binary, f.id)
		seen[k] = true
		at := binaryProduct(f.binary)

		from := f.binary
		if pin := scanned[f.binary]; pin != "" {
			from = f.binary + ", from " + pin + ","
		}

		_, ok := listed[k]
		switch {
		case f.fixed && ok:
			out = append(out, result{at, ruleBinaryFixed, fmt.Sprintf(
				"%s reaches %s, accepted in %s, but a tagged release now fixes it: update the binary "+
					"or build it here, and drop the statement", from, f.id, listed[k].File)})
		case f.fixed:
			out = append(out, result{at, ruleBinaryFixed, fmt.Sprintf(
				"%s reaches %s, which a tagged release fixes: update the binary or build it here",
				from, f.id)})
		case !ok:
			out = append(out, result{at, ruleBinaryUnaccepted, fmt.Sprintf(
				"%s reaches %s, which no tagged release fixes: accept it with an OpenVEX statement "+
					"that %s is not_affected, and why", from, f.id, at)})
		}
	}

	for _, a := range acc {
		if !seen[key(a.Binary, a.ID)] {
			out = append(out, result{
				a.File, ruleAcceptanceOutlives,
				fmt.Sprintf("%s no longer reaches %s; drop the statement", a.Binary, a.ID),
			})
		}
	}

	return out
}
