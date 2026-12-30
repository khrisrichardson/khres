// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package behind

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// golang starts the purl of a Go module, and purl any.
const golang, purl = "pkg:golang/", "pkg:"

// statement is one of the clients setting, which says which clients stay behind a server.
type statement struct {
	// written is the statement as it stands.
	written string
	clients []client
	// except are the names of the modules that are no client, though a client's name matches.
	except []string
	// server is the server's purl, in its canonical form, and files the patterns of the files
	// that pin it, or none for any file.
	server string
	files  []string
}

// client is a Go module, or a pattern of them, and the template of its newest version.
type client struct{ name, template string }

// parse returns the statement written.
func parse(written string) (*statement, error) {
	s := &statement{written: written}

	for word := range strings.FieldsSeq(written) {
		if err := s.add(word); err != nil {
			return nil, fmt.Errorf("the clients setting's %q: %q %w", written, word, err)
		}
	}

	switch {
	case len(s.clients) == 0:
		return nil, fmt.Errorf("the clients setting's %q names no client: state one as "+
			"pkg:golang/example.com/client@{{major}}.{{minor}}", written)
	case s.server == "":
		return nil, fmt.Errorf("the clients setting's %q names no server: state its purl, without "+
			"a version", written)
	}

	return s, nil
}

// add adds what word says to s.
func (s *statement) add(word string) error {
	if name, ok := strings.CutPrefix(word, "!"); ok {
		if !strings.HasPrefix(name, golang) {
			return errors.New("leaves out what is no Go module")
		}

		s.except = append(s.except, name)

		return nil
	}

	if !strings.HasPrefix(word, purl) {
		s.files = append(s.files, word)

		return nil
	}

	name, template, versioned := strings.Cut(word, "@")
	if !versioned {
		if s.server != "" {
			return errors.New("is a second server, or a client without its version")
		}

		server, err := marker.Canonical(name)
		if err != nil {
			return fmt.Errorf("cannot be read as a purl: %w", err)
		}

		s.server = server

		return nil
	}

	if !strings.HasPrefix(name, golang) {
		return errors.New("has the version of a client, and only a Go module can be one")
	}

	if err := checkTemplate(template); err != nil {
		return err
	}

	s.clients = append(s.clients, client{name: name, template: template})

	return nil
}

// The placeholders of a client's version, each a part of the server's.
const major, minor, patch = "{{major}}", "{{minor}}", "{{patch}}"

var (
	// placeholder matches what looks like one.
	placeholder = regexp.MustCompile(`\{\{.*?\}\}`)
	// numbers matches a template once each placeholder is a number: a minor release, or that
	// and the patch, which is the server's.
	numbers = regexp.MustCompile(`^\d+\.\d+$`)
)

// checkTemplate returns why template gives no client's version, or nil.
func checkTemplate(template string) error {
	for _, one := range placeholder.FindAllString(template, -1) {
		if one != major && one != minor && one != patch {
			return fmt.Errorf("has %s, which is none of %s, %s and %s", one, major, minor, patch)
		}
	}

	release := strings.TrimSuffix(template, "."+patch)
	if !placeholder.MatchString(release) || strings.Contains(release, patch) ||
		!numbers.MatchString(placeholder.ReplaceAllString(release, "0")) {
		return fmt.Errorf("has the version %q: want a minor release made of the server's, as "+
			"0.%s, and .%s after it to stay at the server's patch too", template, minor, patch)
	}

	return nil
}
