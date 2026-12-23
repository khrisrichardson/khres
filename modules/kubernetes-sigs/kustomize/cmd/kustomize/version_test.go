// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"testing"
)

const (
	// gitModule is the module of the git/git pin transformer, and pseudo a
	// version of a commit with no tag.
	gitModule = "github.com/khrisrichardson/khres/modules/git/git"
	pseudo    = "v0.0.0-20261206120000-0123456789ab"
)

// A module of the repository that syft leaves unknown gets the version, in its
// package URL too; any other package keeps its own.
func TestStampSPDX(t *testing.T) {
	doc := `{"spdxVersion": "SPDX-2.3", "packages": [
	  {"name": "` + gitModule + `", "versionInfo": "UNKNOWN", "externalRefs": [
	    {"referenceType": "cpe23Type",
	     "referenceLocator": "cpe:2.3:a:khrisrichardson:git:*:*:*:*:*:*:*:*"},
	    {"referenceType": "purl", "referenceLocator": "pkg:golang/` + gitModule + `"}]},
	  {"name": "github.com/spf13/cobra", "versionInfo": "v1.10.2", "externalRefs": [
	    {"referenceType": "purl", "referenceLocator": "pkg:golang/github.com/spf13/cobra@v1.10.2"}]},
	  {"name": "github.com/other/thing", "versionInfo": "UNKNOWN"}]}`

	out, err := stampSPDX([]byte(doc), []string{gitModule}, pseudo)
	if err != nil {
		t.Fatal(err)
	}

	var d struct {
		Packages []struct {
			Name         string `json:"name"`
			VersionInfo  string `json:"versionInfo"`
			ExternalRefs []struct {
				ReferenceType    string `json:"referenceType"`
				ReferenceLocator string `json:"referenceLocator"`
			} `json:"externalRefs"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(out, &d); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		gitModule:                pseudo,
		"github.com/spf13/cobra": "v1.10.2",
		"github.com/other/thing": spdxUnknown,
	}
	for _, p := range d.Packages {
		if p.VersionInfo != want[p.Name] {
			t.Errorf("%s: version %q, want %q", p.Name, p.VersionInfo, want[p.Name])
		}
	}

	git := d.Packages[0].ExternalRefs
	if got, want := git[1].ReferenceLocator, "pkg:golang/"+gitModule+"@"+pseudo; got != want {
		t.Errorf("purl %q, want %q", got, want)
	}

	if got := git[0].ReferenceLocator; got != "cpe:2.3:a:khrisrichardson:git:*:*:*:*:*:*:*:*" {
		t.Errorf("cpe changed to %q", got)
	}
}

// A component that Go's build info gives (devel) gets the version when it is a
// module of the repository or a package in one, wherever it is in the document;
// its bom-ref, which other entries refer to, and every other component stay.
func TestStampCycloneDX(t *testing.T) {
	main := gitModule + "/cmd/transform"
	doc := `{"bomFormat": "CycloneDX", "version": 1,
	  "metadata": {"component": {
	    "bom-ref": "pkg:golang/` + main + `", "name": "` + main + `", "version": "(devel)"}},
	  "components": [
	    {"name": "github.com/other/thing/cmd", "version": "(devel)"},
	    {"name": "github.com/spf13/cobra", "version": "v1.10.2"}]}`

	out, err := stampCycloneDX([]byte(doc), []string{gitModule}, pseudo)
	if err != nil {
		t.Fatal(err)
	}

	var d struct {
		Version  json.Number `json:"version"`
		Metadata struct {
			Component struct {
				BOMRef  string `json:"bom-ref"`
				Version string `json:"version"`
			} `json:"component"`
		} `json:"metadata"`
		Components []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"components"`
	}
	if err := json.Unmarshal(out, &d); err != nil {
		t.Fatal(err)
	}

	if d.Version != "1" {
		t.Errorf("document version %q, want 1", d.Version)
	}

	if c := d.Metadata.Component; c.Version != pseudo || c.BOMRef != "pkg:golang/"+main {
		t.Errorf("main component %+v, want version %q and its bom-ref kept", c, pseudo)
	}

	for _, c := range d.Components {
		if c.Version == pseudo {
			t.Errorf("%s: stamped, but is no workspace module", c.Name)
		}
	}
}

// ownPackage matches a module and its packages, not a module whose path only
// starts the same.
func TestOwnPackage(t *testing.T) {
	for name, want := range map[string]bool{
		gitModule:                true,
		gitModule + "/cmd/git":   true,
		gitModule + "-extra":     false,
		"github.com/spf13/cobra": false,
	} {
		if got := ownPackage(name, []string{gitModule}); got != want {
			t.Errorf("ownPackage(%q) = %v, want %v", name, got, want)
		}
	}
}

// A version must be one Go accepts for a module.
func TestCheckVersion(t *testing.T) {
	for version, ok := range map[string]bool{
		pseudo:   true,
		"v1.2.3": true,
		"1.2.3":  false,
		"main":   false,
	} {
		if err := checkVersion(version); (err == nil) != ok {
			t.Errorf("checkVersion(%q) = %v, want ok %v", version, err, ok)
		}
	}
}
