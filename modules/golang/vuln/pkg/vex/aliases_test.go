// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package vex_test

import (
	"bytes"
	"slices"
	"testing"

	openvex "github.com/openvex/go-vex/pkg/vex"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
)

// TestWithAliases checks which IDs a statement gets: those that stand for what it already
// names, and none of another vulnerability.
func TestWithAliases(t *testing.T) {
	// The statement of stating names known and alias.
	const (
		known, alias = "GO-0", "GHSA-0"
		added        = "GHSA-new"
	)

	for name, tc := range map[string]struct {
		aliases map[string][]string
		want    []openvex.VulnerabilityID
	}{
		"one of its name":  {map[string][]string{added: {known}}, ids(alias, added)},
		"one of its alias": {map[string][]string{added: {alias}}, ids(alias, added)},
		"one of all it names": {
			map[string][]string{added: {alias, known}}, ids(alias, added),
		},
		"one of another too": {map[string][]string{added: {known, "CVE-1"}}, nil},
		"one it names":       {map[string][]string{alias: {known}}, nil},
		"one of another":     {map[string][]string{added: {"CVE-1"}}, nil},
		"one with no others": {map[string][]string{added: nil}, nil},
		"one of one it gets": {
			map[string][]string{added: {known}, "CVE-2": {added}}, ids(alias, added),
		},
		"no aliases": {nil, nil},
		"several, in order": {
			map[string][]string{"B": {known}, "A": {known}}, ids("A", "B", alias),
		},
	} {
		t.Run(name, func(t *testing.T) {
			doc := []byte(stating(textPURL))

			got, changed, err := vex.WithAliases(doc, tc.aliases)
			if err != nil {
				t.Fatal(err)
			}

			if changed != (tc.want != nil) {
				t.Fatalf("changed = %v, want %v", changed, !changed)
			}

			if !changed {
				if !bytes.Equal(got, doc) {
					t.Errorf("it rewrote a document that it added nothing to")
				}

				return
			}

			v, err := openvex.Parse(got)
			if err != nil {
				t.Fatal(err)
			}

			if len(v.Statements) != 1 || !slices.Equal(v.Statements[0].Vulnerability.Aliases, tc.want) {
				t.Errorf("statements = %+v, want one with aliases %v", v.Statements, tc.want)
			}
		})
	}

	if _, _, err := vex.WithAliases([]byte("none"), nil); err == nil {
		t.Error("it read a document that is not OpenVEX")
	}
}

// ids returns names as OpenVEX types them.
func ids(names ...openvex.VulnerabilityID) []openvex.VulnerabilityID { return names }
