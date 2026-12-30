// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tags

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// releaseType starts the type of the statement that GitHub signs of a release.
const releaseType = "https://in-toto.io/attestation/release/"

// errNoStatement is why a bundle says nothing of what it signs.
var errNoStatement = errors.New("it holds no statement")

// Statement is what a Sigstore bundle signs, whoever signed it.
type Statement struct {
	payload []byte

	Subject []struct {
		// Name is a file's, and URI what is no file.
		Name   string            `json:"name"`
		URI    string            `json:"uri"`
		Digest map[string]string `json:"digest"`
	} `json:"subject"`
	PredicateType string `json:"predicateType"`
}

// ReadStatement returns what bundle, a Sigstore bundle in JSON, signs. It verifies nothing.
func ReadStatement(bundle string) (*Statement, error) {
	var signed struct {
		Envelope struct {
			// Go decodes the base64 of a field of bytes.
			Payload []byte `json:"payload"`
		} `json:"dsseEnvelope"`
	}
	if err := json.Unmarshal([]byte(bundle), &signed); err != nil {
		return nil, fmt.Errorf("read a Sigstore bundle: %w", err)
	}

	s := &Statement{payload: signed.Envelope.Payload}
	if len(s.payload) == 0 {
		return nil, fmt.Errorf("read a Sigstore bundle: %w", errNoStatement)
	}

	if err := json.Unmarshal(s.payload, s); err != nil {
		return nil, fmt.Errorf("read a statement: %w", err)
	}

	return s, nil
}

// Of reports whether s is of the one file called name with digest, as sha256:<hex>.
func (s *Statement) Of(name, digest string) bool {
	return len(s.Subject) == 1 && s.Subject[0].Name == name &&
		"sha256:"+s.Subject[0].Digest["sha256"] == digest
}

// Subjects returns the names of what s is of, to print.
func (s *Statement) Subjects() string {
	names := make([]string, len(s.Subject))
	for i, subject := range s.Subject {
		names[i] = subject.Name + subject.URI + " " + fmt.Sprint(subject.Digest)
	}

	return strings.Join(names, ", ")
}

// Commit returns the commit of repository, as https://github.com/example/tool, that s, a
// SLSA provenance, says was built.
func (s *Statement) Commit(repository string) (string, error) {
	return commitOf(s.payload, repository)
}

// Releases reports whether s is GitHub's of a release of repository, as example/tool, made
// at the tag version from commit.
func (s *Statement) Releases(repository, version, commit string) bool {
	if !strings.HasPrefix(s.PredicateType, releaseType) {
		return false
	}

	for _, subject := range s.Subject {
		if subject.URI == "pkg:github/"+repository+"@"+version && subject.Digest["sha1"] == commit {
			return true
		}
	}

	return false
}
