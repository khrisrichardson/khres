// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package report writes what a lookup found of a workspace's marked pins as
// Renovate's report.json, the form pkg/pins/apply reads. Each package at one
// version is an entry, named by its purl as pins.json names it, that says
// whether the pin is current, moves, is held or could not be looked up. Where
// the lookup found different things of its pins, each file that holds one has an
// entry of its own, with the file as its depType.
//
// It uses the fields Renovate has and adds none. Renovate marks a version it
// holds as too young with pendingChecks. This package marks every held version
// so, whatever holds it, and says what does in the entry's prBodyNotes.
package report

import (
	"cmp"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// State is what a lookup found of a pin.
type State int

// The states of a pin. The zero one is Unreadable, so a pin nothing was said of
// never reads as current.
const (
	// Unreadable is a pin whose source could not be read, or that nothing looked
	// up. Its Why says which.
	Unreadable State = iota
	// Current is a pin at the version its lookup picks.
	Current
	// Moves is a pin with a newer version that it moves to.
	Moves
	// Held is a pin with a newer version that it does not move to yet.
	Held
	// Follows is a pin that no lookup moves, since it is written from a file of the
	// workspace.
	Follows
	// Skipped is a pin that no lookup asks about, since something else moves it.
	Skipped
)

// Found is what a lookup found of one pin.
type Found struct {
	Pin   marker.Pin
	State State

	// To is the pin as it is once it Moves, or as a Held one is not yet. Its Digest is
	// empty where the pin has none or the lookup did not say.
	To marker.Pin
	// Older are other versions a pin that Moves may take, newer than its own and older
	// than To, for whoever applies the report to take when it finds To unfit, as an image
	// that is too new.
	Older []marker.Pin
	// Published is when To's version was published, as RFC 3339, or empty when the
	// lookup did not say.
	Published string
	// Newer is a version newer than the one the pin moves to, passed over as too
	// young, or empty.
	Newer string
	// Young are the versions the release age alone keeps the pin from, oldest first, or
	// only the newest of them, for whoever finds that one fixes a known vulnerability.
	// The report names only Newer.
	Young []marker.Pin
	// Waits is a version newer than To that something other than its age keeps the pin
	// from, or nil. A pin that is Held by that alone has it as To.
	Waits *Waits
	// Undated is true of a pin that is Held only since its source gives no date of To, for
	// whoever can tell it another way.
	Undated bool
	// Withdrawn says that the package's publisher withdrew every version, the pin's too,
	// with the publisher's own message when it gave one, or is empty.
	Withdrawn string
	// Fixes is true of a move made early, to fix a known vulnerability.
	Fixes bool
	// Why says more of State, in words.
	Why string
}

// Waits is a version a pin does not move to, and why.
type Waits struct {
	To  marker.Pin
	Why string
}

// The names Renovate gives a workspace it reads where it stands, the manager that
// reads pins.json, that file, and the manager that reads go.mod files.
const (
	repository = "local"
	manager    = "jsonata"
	inventory  = "pins.json"
	goModules  = "gomod"
)

type document struct {
	Problems     []problem           `json:"problems"`
	Repositories map[string]checkout `json:"repositories"`
}

type checkout struct {
	Problems     []problem                `json:"problems"`
	Branches     []struct{}               `json:"branches"`
	PackageFiles map[string][]packageFile `json:"packageFiles"`
}

type problem struct {
	Message string `json:"msg"`
}

type packageFile struct {
	PackageFile string       `json:"packageFile"`
	Deps        []dependency `json:"deps"`
}

type dependency struct {
	DepName        string `json:"depName"`
	DepType        string `json:"depType,omitempty"`
	CurrentValue   string `json:"currentValue"`
	CurrentDigest  string `json:"currentDigest,omitempty"`
	CurrentVersion string `json:"currentVersion,omitempty"`
	SkipReason     string `json:"skipReason,omitempty"`
	// Deprecation is the message of a package its publisher gave up.
	Deprecation string    `json:"deprecationMessage,omitempty"`
	Updates     []update  `json:"updates"`
	Warnings    []warning `json:"warnings"`
}

type update struct {
	NewValue             string   `json:"newValue"`
	NewDigest            string   `json:"newDigest,omitempty"`
	ReleaseTimestamp     string   `json:"releaseTimestamp,omitempty"`
	PendingChecks        bool     `json:"pendingChecks,omitempty"`
	PendingVersions      []string `json:"pendingVersions,omitempty"`
	IsVulnerabilityAlert bool     `json:"isVulnerabilityAlert,omitempty"`
	PrBodyNotes          []string `json:"prBodyNotes,omitempty"`
}

type warning struct {
	Topic   string `json:"topic"`
	Message string `json:"message"`
}

// Write returns the report of found, the pins of a workspace, in their order, and
// of problems, what went wrong that is about no one pin.
//
// Pins of one package at one version are one entry when the lookup found the
// same of each. When it did not, as of two pins that follow different policies,
// each file has an entry, whose depType is the file. A file whose own pins of one
// package differ has an entry for each finding, and pkg/pins/apply refuses the
// report, since it could not tell which entry is about which pin.
func Write(found []Found, problems []string) (string, error) {
	deps := []dependency{}
	apart := differing(found)

	for i := range found {
		dep := dependencyOf(&found[i])
		if apart[placeOf(&found[i].Pin)] {
			dep.DepType = found[i].Pin.File
		}

		if !slices.ContainsFunc(deps, func(d dependency) bool {
			return reflect.DeepEqual(d, dep)
		}) {
			deps = append(deps, dep)
		}
	}

	return written(manager, []packageFile{{PackageFile: inventory, Deps: deps}}, problems)
}

// written returns the report of files, which the manager by reads, and of problems.
func written(by string, files []packageFile, problems []string) (string, error) {
	logged := make([]problem, len(problems))
	for i, message := range problems {
		logged[i] = problem{Message: message}
	}

	text, err := json.MarshalIndent(document{
		Problems: logged,
		Repositories: map[string]checkout{repository: {
			Problems: []problem{}, Branches: []struct{}{},
			PackageFiles: map[string][]packageFile{by: files},
		}},
	}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("write the report: %w", err)
	}

	return string(text) + "\n", nil
}

// Requirement is what a lookup found of a module a go.mod requires.
type Requirement struct {
	Found

	// Module is its module path, which the purl has in lower case.
	Module string
	// Replaced is true of one a replace directive reads from elsewhere, which no lookup
	// moves.
	Replaced bool
}

// WriteRequirements returns the report of found, the requirements of a workspace's go.mod
// files, in their order, and of problems, as Write does. Each go.mod is a file of its own
// and each requirement an entry named by its module path, as Renovate's own report has
// them.
func WriteRequirements(found []Requirement, problems []string) (string, error) {
	files := []packageFile{}

	for i := range found {
		dep := dependencyOf(&found[i].Found)
		dep.DepName, dep.DepType = found[i].Module, "require"

		if found[i].Replaced {
			dep.SkipReason = "local-dependency"
		}

		at := slices.IndexFunc(files, func(f packageFile) bool {
			return f.PackageFile == found[i].Pin.File
		})
		if at < 0 {
			at = len(files)
			files = append(files, packageFile{PackageFile: found[i].Pin.File})
		}

		files[at].Deps = append(files[at].Deps, dep)
	}

	return written(goModules, files, problems)
}

// place is a package at one version, which one entry is about unless what was found
// of its pins differs.
type place struct {
	name, version, digest string
}

// placeOf returns the place of p.
func placeOf(p *marker.Pin) place {
	return place{name: p.Named(), version: p.Version, digest: p.Digest}
}

// differing returns the places of found whose pins the lookup found different
// things of.
func differing(found []Found) map[place]bool {
	first, apart := map[place]dependency{}, map[place]bool{}

	for i := range found {
		at, dep := placeOf(&found[i].Pin), dependencyOf(&found[i])

		was, seen := first[at]
		if !seen {
			first[at] = dep

			continue
		}

		if !reflect.DeepEqual(was, dep) {
			apart[at] = true
		}
	}

	return apart
}

// Unread returns the packages of found that could not be looked up, each with
// why, once each and in their order.
func Unread(found []Found) []string {
	var unread []string

	for i := range found {
		if found[i].State != Unreadable {
			continue
		}

		says := fmt.Sprintf("%s at %s: %s", found[i].Pin.Named(), found[i].Pin.Version,
			why(&found[i]))
		if !slices.Contains(unread, says) {
			unread = append(unread, says)
		}
	}

	return unread
}

// dependencyOf returns the entry of f. A state this package does not know is
// written as one that could not be looked up.
func dependencyOf(f *Found) dependency {
	d := dependency{
		DepName: f.Pin.Named(), CurrentValue: f.Pin.Version, CurrentDigest: hex(&f.Pin),
		CurrentVersion: f.Pin.Version, Deprecation: f.Withdrawn,
		Updates: []update{}, Warnings: []warning{},
	}

	switch f.State {
	case Current:
	case Moves, Held:
		u := update{
			NewValue: f.To.Version, NewDigest: hex(&f.To), ReleaseTimestamp: f.Published,
			PendingChecks: f.State == Held, IsVulnerabilityAlert: f.Fixes,
		}

		if f.Newer != "" {
			u.PendingVersions = []string{f.Newer}
		}

		if f.Why != "" {
			u.PrBodyNotes = []string{f.Why}
		}

		for i := range f.Older {
			d.Updates = append(d.Updates, update{NewValue: f.Older[i].Version, NewDigest: hex(&f.Older[i])})
		}

		d.Updates = append(d.Updates, u)

		if f.Waits != nil {
			d.Updates = append(d.Updates, update{
				NewValue: f.Waits.To.Version, NewDigest: hex(&f.Waits.To), PendingChecks: true,
				PrBodyNotes: []string{f.Waits.Why},
			})
		}
	case Follows, Skipped:
		d.SkipReason = "disabled"
	case Unreadable:
		d.unread(why(f))
	default:
		d.unread(why(f))
	}

	return d
}

// unread makes d the entry of a package that could not be looked up, for why.
func (d *dependency) unread(why string) {
	d.CurrentVersion = ""
	d.Warnings = append(d.Warnings, warning{Topic: d.DepName, Message: why})
}

// why returns why nothing could be learned of f.
func why(f *Found) string {
	return cmp.Or(f.Why, "nothing says why")
}

// hex returns what fixes the content of p as a report writes it: with its
// algorithm, but for a commit.
func hex(p *marker.Pin) string {
	if p.Digest == "" || p.Algorithm == "sha1" {
		return p.Digest
	}

	return p.Algorithm + ":" + p.Digest
}
