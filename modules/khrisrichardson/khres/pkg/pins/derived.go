// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"fmt"
	"strconv"
	"strings"

	packageurl "github.com/package-url/packageurl-go"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// SetterOf returns the setter that names the source p's marker does, which a pin with
// a marker alone, as a Go constant, has none to say: what Purl reads back as p's
// purl. A subpath, which says what of the source is used, is no part of it.
//
// It fails for a purl that no setter reads back as, as one of a Go module, so a pin
// is never looked up at another source than its marker names.
func SetterOf(p *marker.Pin) (string, error) {
	of, err := packageurl.FromString(p.Purl)
	if err != nil {
		return "", fmt.Errorf("%s: %w", p.Purl, err)
	}

	of.Subpath = ""
	setter := setterAt(&of)

	if setter == "" || strings.ContainsAny(setter, "{} \t") {
		return "", fmt.Errorf("no setter names %s", p.Written)
	}

	if purl, err := Purl(setter); err != nil {
		return "", fmt.Errorf("no setter names %s: %w", p.Written, err)
	} else if purl, err = marker.Canonical(purl); err != nil || purl != of.ToString() {
		return "", fmt.Errorf("no setter names %s", p.Written)
	}

	return setter, nil
}

// setterAt returns the setter that may name the source of a purl, or nothing for a type
// that no setter names.
func setterAt(is *packageurl.PackageURL) string {
	qualifiers := is.Qualifiers.Map()
	name := is.Name

	if is.Namespace != "" {
		name = is.Namespace + "/" + name
	}

	switch is.Type {
	case packageurl.TypeApk:
		return hosts.WolfiRepository + "?name=" + is.Name
	case packageurl.TypeCargo:
		return "https://crates.io/crates/" + name
	case packageurl.TypeGeneric:
		return qualifiers["download_url"]
	case packageurl.TypeGithub:
		if file := qualifiers["file_name"]; file != "" {
			return "https://github.com/" + name + "/releases/latest/download/" + file
		}

		return "https://github.com/" + name + ".git"
	case packageurl.TypeNPM:
		return "https://www.npmjs.com/package/" + name
	case packageurl.TypeOCI:
		return qualifiers["repository_url"]
	default:
		return ""
	}
}

// SetLines returns the lines of a YAML file that pin p under key by the setter SetterOf
// returns, for what reads setters alone. The first is marked with the purl of its source.
// A second holds the name of a release's file that the purl names by a pattern, which
// the file's own setter doesn't say. It fails where SetterOf does, and for a pin no
// setter writes in its form.
func SetLines(key string, p *marker.Pin) (string, error) {
	template, err := templateOf(p)
	if err != nil {
		return "", err
	}

	source, _, _ := strings.Cut(p.Purl, "#")
	if source, err = marker.Readable(source); err != nil {
		return "", err
	}

	value := p.Value()
	if repository, ok := commitAlone(p); ok {
		value = repository + "@" + value
	}

	lines := fmt.Sprintf("%s: %s %s %s\n", key, strconv.Quote(value), marker.Key.Comment(source),
		setters.Default.Comment(template))

	setter, _ := BareSetter(template)
	if _, file, ok := p.ReleaseFile(); ok && strings.Contains(setter, "*") {
		lines += fmt.Sprintf("%sFile: %s %s\n", key, strconv.Quote(file),
			setters.Default.Comment("${"+setter+assetSuffix+"}"))
	}

	return lines, nil
}

// commitAlone returns the GitHub repository, as owner/name, whose commit p pins with no
// version beside it, and false for any other pin.
func commitAlone(p *marker.Pin) (repository string, ok bool) {
	address, ok := p.CommitAlone()

	return strings.TrimPrefix(address, "https://github.com/"), ok
}

// templateOf returns the setter comment that writes p's Value as p holds it: a version
// alone, a Git tag with its commit, a commit alone after its repository, or an image's tag
// or a file's release with its digest. It fails where SetterOf does, and for a pin no
// setter writes in its form, as a file that no digest fixes.
func templateOf(p *marker.Pin) (string, error) {
	setter, err := SetterOf(p)
	if err != nil {
		return "", err
	}

	if repository, ok := commitAlone(p); ok && strings.HasSuffix(setter, ".git") {
		return repository + "@${" + setter + commitSuffix + "}", nil
	}

	return versionTemplate(p, setter)
}

// versionTemplate returns what templateOf does for p, a pin that has a version, or a
// digest of something other than a commit, whose setter is setter.
func versionTemplate(p *marker.Pin, setter string) (string, error) {
	_, isTagCommit := p.TagCommit()
	_, isImage := p.Repository()
	isGitHub := strings.HasPrefix(p.Purl, "pkg:github/")
	isFile := strings.HasPrefix(p.Purl, "pkg:generic/") ||
		isGitHub && !strings.HasSuffix(setter, ".git")

	switch {
	case isTagCommit && isGitHub && !isFile:
		return "${" + setter + "}@sha1:${" + setter + commitSuffix + "}", nil
	case p.Algorithm == "sha256" && (isImage || isFile), p.Digest == "" && !isImage && !isFile:
		return "${" + setter + "}", nil
	case p.Digest == "" && isImage:
		return "${" + setter + ":tag}", nil
	default:
		return "", fmt.Errorf("no setter writes %s as %q", p.Written, p.Value())
	}
}
