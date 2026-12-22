// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package sources

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	packageurl "github.com/package-url/packageurl-go"
	"go.yaml.in/yaml/v3"
)

// LockFile is the name of a module's lock, beside its sources.
const LockFile = "sources.lock.yaml"

// The algorithms a digest is keyed by, as in-toto's ResourceDescriptor names
// them: the SHA-256 of a file or an image, and the commit a Git tag names.
const (
	SHA256    = "sha256"
	GitCommit = "gitCommit"
)

// digestValues match each algorithm's value: lower-case hex, and for a commit
// a SHA-1 or a SHA-256 object ID, as git and Dagger take one.
var digestValues = map[string]*regexp.Regexp{
	SHA256:    regexp.MustCompile(`^[0-9a-f]{64}$`),
	GitCommit: regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`),
}

// Lock is a module's lock: the version of each source it runs with, and the
// digest that fixes what that version is.
type Lock struct {
	// Sources holds one entry for each source, in order by purl.
	Sources []Locked `yaml:"sources"`
}

// Locked is one source of a lock. Its digest and assets take the vocabulary
// of in-toto's ResourceDescriptor, which SLSA provenance and the SBOM and
// signing tools here speak: a digest is a map from algorithm to value.
type Locked struct {
	// Purl names the source by its purl, without a version.
	Purl string `yaml:"purl"`
	// Version is the source's version: a package's version, or a tag.
	Version string `yaml:"version"`
	// Digest fixes what Version names: the sha256 of an image or a file, or
	// the gitCommit a GitHub repository's tag names, for a build from source.
	Digest map[string]string `yaml:"digest,omitempty"`
	// Assets are the files of a GitHub release the module downloads, in order
	// by pattern.
	Assets []Asset `yaml:"assets,omitempty"`
}

// Asset is a file of a GitHub release, as a ResourceDescriptor names one.
type Asset struct {
	// Name is the file's name in the release.
	Name string `yaml:"name"`
	// Pattern is the file's name with * where the release's version goes in
	// it, as the release's download URL names it.
	Pattern string `yaml:"pattern"`
	// Digest is the file's sha256.
	Digest map[string]string `yaml:"digest"`
}

// ParseLock parses and checks a module's lock. A field it does not know is an
// error, as it is for Parse; so is an entry Marshal would refuse.
func ParseLock(contents string) (*Lock, error) {
	dec := yaml.NewDecoder(strings.NewReader(contents))
	dec.KnownFields(true)

	var l Lock
	if err := dec.Decode(&l); err != nil {
		return nil, err
	}

	return &l, l.check()
}

// MarshalLock returns l as YAML in the workspace's style, after header, as
// Marshal returns a module's sources.
func MarshalLock(header string, l *Lock) (string, error) {
	if err := l.check(); err != nil {
		return "", err
	}

	return encode(header, l)
}

// Purls returns the purl of each source l locks, in order.
func (l *Lock) Purls() []string {
	purls := make([]string, 0, len(l.Sources))
	for i := range l.Sources {
		purls = append(purls, l.Sources[i].Purl)
	}

	return purls
}

// check returns why l is not a module's lock, or nil when it is: each source
// is a canonical purl without a version, once and in order, with a version;
// a digest names known algorithms with well-formed values, a gitCommit only
// for a GitHub repository; and only a GitHub release has assets, each with a
// name, a pattern and a sha256, once each and in order.
func (l *Lock) check() error {
	var problems []error

	for i := range l.Sources {
		s := &l.Sources[i]

		if i > 0 && l.Sources[i-1].Purl >= s.Purl {
			problems = append(problems, fmt.Errorf("locks %q after %q: want each once, in order",
				s.Purl, l.Sources[i-1].Purl))
		}

		if err := s.check(); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", s.Purl, err))
		}
	}

	return errors.Join(problems...)
}

// check returns why s is not an entry of a lock, or nil when it is.
func (s *Locked) check() error {
	if err := canonical(s.Purl); err != nil {
		return err
	}

	var problems []error

	if s.Version == "" {
		problems = append(problems, errors.New("no version"))
	}

	github := strings.HasPrefix(s.Purl, "pkg:"+packageurl.TypeGithub+"/")

	problems = append(problems, digestProblems(s.Digest, github)...)

	if _, commits := s.Digest[GitCommit]; len(s.Assets) > 0 && (!github || commits) {
		problems = append(problems, errors.New("assets: want a GitHub release's alone"))
	}

	for i, a := range s.Assets {
		if a.Name == "" || a.Pattern == "" || len(a.Digest) != 1 || a.Digest[SHA256] == "" {
			problems = append(problems,
				fmt.Errorf("asset %+v: want a name, a pattern and a sha256 alone", a))
		}

		problems = append(problems, digestProblems(a.Digest, false)...)

		if i > 0 && s.Assets[i-1].Pattern >= a.Pattern {
			problems = append(problems, fmt.Errorf("asset %q after %q: want each once, in order",
				a.Pattern, s.Assets[i-1].Pattern))
		}
	}

	return errors.Join(problems...)
}

// digestProblems returns why digest is not a digest, each algorithm known and
// its value well-formed, and a gitCommit only where commits says a source has
// them.
func digestProblems(digest map[string]string, commits bool) []error {
	var problems []error

	for _, algorithm := range slices.Sorted(maps.Keys(digest)) {
		value := digest[algorithm]

		pattern, known := digestValues[algorithm]

		switch {
		case !known:
			problems = append(problems, fmt.Errorf("digest %s: want %s or %s", algorithm, SHA256,
				GitCommit))
		case algorithm == GitCommit && !commits:
			problems = append(problems,
				fmt.Errorf("digest %s: only a GitHub repository's tag names one", algorithm))
		case !pattern.MatchString(value):
			problems = append(problems, fmt.Errorf("digest %s %q: want lower-case hex as long as "+
				"the algorithm's", algorithm, value))
		}
	}

	return problems
}
