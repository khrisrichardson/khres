// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package sources reads and writes a module's sources.yaml: the sources of
// what the module runs with, each named by its Package URL (purl, ECMA-427)
// and no version, and the upgrade policy it follows for a source where that
// is not the source's default. A version is what a lock holds, and a policy's
// constraint is what its Transformer holds, so neither is here.
//
// A generated tool module's own CLI is not among them: its tool.yaml names
// that source by how it installs the CLI, as Record.Source returns it.
//
// It also reads and writes the lock beside them, sources.lock.yaml: the
// version of every source the module runs with, its own CLI included, and
// the digest that fixes what each version is.
package sources

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	packageurl "github.com/package-url/packageurl-go"
	"go.yaml.in/yaml/v3"
)

// File is the name of a module's sources, in its directory.
const File = "sources.yaml"

// Sources is a module's sources.
type Sources struct {
	// Requires names each source the module runs with by its purl, without a
	// version, in order and once each.
	Requires []string `yaml:"requires"`
	// Policies names, by the purl of a source the module requires, the
	// policy it follows for that source where it is not the default: the
	// qualifier of the second Transformer for the source, which holds the
	// policy's constraint.
	Policies map[string]string `yaml:"policies,omitempty"`
}

// Parse parses and checks a module's sources. A field it does not know is an
// error, so a file in another shape fails rather than reading as empty; so is
// a purl that is not canonical or names a version, a source required twice or
// out of order, and a policy for a source the module does not require.
func Parse(contents string) (*Sources, error) {
	dec := yaml.NewDecoder(strings.NewReader(contents))
	dec.KnownFields(true)

	var s Sources
	if err := dec.Decode(&s); err != nil {
		return nil, err
	}

	return &s, s.check()
}

// check returns why s is not a module's sources, or nil when it is.
func (s *Sources) check() error {
	var problems []error

	for i, purl := range s.Requires {
		if err := canonical(purl); err != nil {
			problems = append(problems, err)
		}

		if i > 0 && s.Requires[i-1] >= purl {
			problems = append(problems,
				fmt.Errorf("requires %q after %q: want each once, in order", purl, s.Requires[i-1]))
		}
	}

	for purl, policy := range s.Policies {
		if !slices.Contains(s.Requires, purl) {
			problems = append(problems, fmt.Errorf("policy %q for %q, which it does not require",
				policy, purl))
		}

		if policy == "" {
			problems = append(problems, fmt.Errorf("empty policy for %q", purl))
		}
	}

	return errors.Join(problems...)
}

// canonical returns why purl is not a canonical purl without a version, or
// nil when it is one.
func canonical(purl string) error {
	p, err := packageurl.FromString(purl)
	if err != nil {
		return fmt.Errorf("%q: %w", purl, err)
	}

	if p.Version != "" {
		return fmt.Errorf("%q names version %q: a lock holds the version", purl, p.Version)
	}

	if want := p.ToString(); want != purl {
		return fmt.Errorf("%q is not canonical: want %q", purl, want)
	}

	return nil
}

// Marshal returns s as YAML in the workspace's style, after header: two spaces
// deep, with a sequence at its parent key's indentation.
func Marshal(header string, s *Sources) (string, error) {
	if err := s.check(); err != nil {
		return "", err
	}

	return encode(header, s)
}

// encode returns v as YAML in the workspace's style, after header.
func encode(header string, v any) (string, error) {
	b := strings.Builder{}
	b.WriteString(header)

	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	enc.CompactSeqIndent()

	if err := enc.Encode(v); err != nil {
		return "", err
	}

	if err := enc.Close(); err != nil {
		return "", err
	}

	return b.String(), nil
}

// Wolfi returns the purl of the Wolfi package named name.
func Wolfi(name string) string {
	return packageurl.NewPackageURL(packageurl.TypeApk, "wolfi", name, "", nil, "").ToString()
}

// Npm returns the purl of the npm package named name, scoped, as @scope/name,
// or not.
func Npm(name string) string {
	scope, bare, scoped := strings.Cut(name, "/")
	if !scoped {
		scope, bare = "", name
	}

	return packageurl.NewPackageURL(packageurl.TypeNPM, scope, bare, "", nil, "").ToString()
}

// Cargo returns the purl of the crates.io crate named name.
func Cargo(name string) string {
	return packageurl.NewPackageURL(packageurl.TypeCargo, "", name, "", nil, "").ToString()
}

// GitHub returns the purl of the GitHub repository owner/name: the source of
// its tags, commits and releases alike.
func GitHub(owner, name string) string {
	return packageurl.NewPackageURL(packageurl.TypeGithub, owner, name, "", nil, "").ToString()
}

// Repository returns the purl of the repository repo, a host and a path, as
// github.com/owner/name. It fails for a host purl has no type for.
func Repository(repo string) (string, error) {
	host, rest, _ := strings.Cut(repo, "/")
	owner, name, ok := strings.Cut(rest, "/")

	if host != "github.com" || !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return "", fmt.Errorf("repository %q: want github.com/<owner>/<name>", repo)
	}

	return GitHub(owner, name), nil
}

// Image returns the purl of the container image repository ref, its
// registry's host and its path, as ghcr.io/siderolabs/talos.
func Image(ref string) string {
	qualifiers := packageurl.QualifiersFromMap(map[string]string{"repository_url": ref})

	return packageurl.NewPackageURL(packageurl.TypeOCI, "", path.Base(ref), "", qualifiers, "").
		ToString()
}

// Download returns the purl of the file a URL downloads, which no package
// ecosystem names: a generic purl named by the file, with the URL.
func Download(url string) string {
	qualifiers := packageurl.QualifiersFromMap(map[string]string{"download_url": url})

	return packageurl.NewPackageURL(packageurl.TypeGeneric, "", path.Base(url), "", qualifiers, "").
		ToString()
}
