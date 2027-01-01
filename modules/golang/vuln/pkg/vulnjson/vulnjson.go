// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package vulnjson reads the output of govulncheck -format json: a stream of
// messages, one JSON object each, of which it reads the findings, and from each
// advisory whether it names the packages it is of.
package vulnjson

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"golang.org/x/mod/module"
)

// Finding is a vulnerability govulncheck found: its OSV ID, the version that
// fixes it, and the trace from the vulnerable symbol up to the code that
// reaches it.
type Finding struct {
	// OSV is the vulnerability's ID, such as GO-2024-2687.
	OSV string `json:"osv"`
	// FixedVersion is the version that fixes it, or "" when none does.
	FixedVersion string `json:"fixed_version"`
	// Trace is the path to the vulnerability, the vulnerable symbol first.
	Trace []Frame `json:"trace"`
	// unnamed is whether f's advisory names no package of the module f is in.
	unnamed bool
}

// Frame is one step of a finding's trace: the module it is in, and its
// function, which is "" when the finding names only a module or package.
type Frame struct {
	Module   string `json:"module"`
	Function string `json:"function"`
}

// protocolVersion is the version of govulncheck's JSON messages this package
// knows. govulncheck gives a new one to messages that mean something else.
const protocolVersion = "v1.0.0"

// advisory is an OSV entry, of which only the packages it names in each module are read.
type advisory struct {
	ID       string `json:"id"`
	Affected []struct {
		Package struct {
			Name string `json:"name"`
		} `json:"package"`
		EcosystemSpecific struct {
			Imports []struct{} `json:"imports"`
		} `json:"ecosystem_specific"`
	} `json:"affected"`
}

// namesNone reports whether a names no package for some versions of the module name.
func (a *advisory) namesNone(name string) bool {
	for i := range a.Affected {
		of := &a.Affected[i]
		if of.Package.Name == name && len(of.EcosystemSpecific.Imports) == 0 {
			return true
		}
	}

	return false
}

// message is one object of the stream, of which only an advisory and a finding are read,
// and the config every scan starts with, which says how the rest is written.
type message struct {
	Config *struct {
		ProtocolVersion string `json:"protocol_version"`
	} `json:"config"`
	OSV     *advisory `json:"osv"`
	Finding *Finding  `json:"finding"`
}

// Reached reports whether the code reaches f's vulnerable function, not only
// imports its module or package.
func (f *Finding) Reached() bool {
	return len(f.Trace) > 0 && f.Trace[0].Function != ""
}

// Unknown reports whether f does not tell if the code reaches it: its advisory names no
// package, so any use of the module may, and f names no function. That is all govulncheck
// writes of such an advisory for a binary stripped of its symbols.
func (f *Finding) Unknown() bool {
	return !f.Reached() && f.unnamed
}

// Tagged reports whether a tagged release fixes f: a fixed version that is
// not a pseudo-version, which names an untagged commit.
func (f *Finding) Tagged() bool {
	return f.FixedVersion != "" && !module.IsPseudoVersion(f.FixedVersion)
}

// Findings returns the findings of stream, a govulncheck JSON stream, in its
// order, skipping every other message. A stream with no config message, such as
// an empty one, is an error: govulncheck writes one before it scans, so nothing
// was scanned, which is not the same as nothing found.
func Findings(stream io.Reader) ([]Finding, error) {
	var (
		found      []Finding
		scanned    bool
		advisories = map[string]*advisory{}
	)

	dec := json.NewDecoder(stream)

	for {
		var m message

		err := dec.Decode(&m)
		if errors.Is(err, io.EOF) && !scanned {
			return nil, errors.New("read the govulncheck JSON stream: it has no config message, " +
				"so nothing was scanned")
		}

		if errors.Is(err, io.EOF) {
			for i := range found {
				f := &found[i]
				if a := advisories[f.OSV]; a != nil && len(f.Trace) > 0 {
					f.unnamed = a.namesNone(f.Trace[0].Module)
				}
			}

			return found, nil
		}

		if err != nil {
			return nil, fmt.Errorf("read the govulncheck JSON stream: %w", err)
		}

		if m.Config != nil {
			if m.Config.ProtocolVersion != protocolVersion {
				return nil, fmt.Errorf("read the govulncheck JSON stream: it has protocol version %q, "+
					"and only %s is known", m.Config.ProtocolVersion, protocolVersion)
			}

			scanned = true
		}

		if m.OSV != nil {
			advisories[m.OSV.ID] = m.OSV
		}

		if m.Finding != nil {
			found = append(found, *m.Finding)
		}
	}
}
