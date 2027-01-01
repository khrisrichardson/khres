// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package renovate has Renovate look up a workspace's marked pins. Ask writes what
// Renovate is asked, a run for each registry, and Found reads its answers.
//
// Renovate stops at the first registry that refuses it, whatever that one or another
// answered before, and says nothing of any package it was asked about. In a run of its
// own, a registry that refuses costs its own pins and no others. GitHub, and a host asked
// for a file that names the newest version, cost only the pins they refuse to answer for.
//
// What a pin may move to is the update policy's to say, not Renovate's: each pin has a
// rule here, of what the policy says of it. A pin the policy narrows is asked about
// twice, once within what it allows and once without, so a version that is held is
// named and never passed over in silence.
package renovate

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// The files a run reads, from the root of the directory Renovate is given.
const (
	// ConfigFile is Renovate's configuration.
	ConfigFile = "renovate.json"
	// PackagesFile lists the packages Renovate looks up.
	PackagesFile = "packages.json"
)

// Pin is a pin to look up.
type Pin struct {
	marker.Pin

	// Module is the module path of a requirement of a go.mod, whose purl is in lower case,
	// and empty for any other pin.
	Module string
	// Newer are the versions of Module newer than the pin's, as Go lists them: without the
	// ones its authors withdrew, which Renovate offers all the same.
	Newer []string
	// Within are those of Newer in the range the update policy states for the pin. Without
	// them a requirement with a range stays where it is.
	Within []string
	// Follows is the file of the workspace the pin is written from, which is not looked
	// up, or empty.
	Follows string
	// Elsewhere is why the pin is not looked up though it may have a newer version, since
	// something else moves it, or empty.
	Elsewhere string
	// Tag is the Git tag that names the commit of a pin with no version beside it, as a
	// GitHub Action's, or empty when none does.
	Tag string
	// Registry is the address of the registry of an npm package that is not of npm's own, when
	// there is a token to ask it with, and empty for any other pin.
	Registry string
	// Untold is why Tag, or Newer of a requirement, or whether there is such a token, is not
	// known, or why the Git repository of the pin can't be asked, or nil.
	Untold error
}

// Run is what Renovate is asked of one registry.
type Run struct {
	// Registry is the host whose pins these are, as ghcr.io.
	Registry string
	// Config and Packages are the contents of ConfigFile and PackagesFile.
	Config, Packages string
}

// Asked is what Renovate is asked about a workspace's pins.
type Asked struct {
	// Runs are what each registry is asked, by its name.
	Runs []Run

	pins []Pin
	// sources are where each of pins is looked up, and unasked why one is not.
	sources []source
	unasked []error
	// narrow is true of a pin that may not move to every newer version, and ranges are
	// what the policy states of each.
	narrow []bool
	ranges []string
	// dated is true of a pin that waits for a release with a date, though its source gives
	// none: it has an age to wait for, and the policy does not say that it may move without.
	dated []bool
	// proxies are the module proxies that the policy names, if any.
	proxies []policy.ModuleProxy
}

// configuration is Renovate's, with the options used here.
type configuration struct {
	EnabledManagers        []string                    `json:"enabledManagers"`
	CustomManagers         []customManager             `json:"customManagers"`
	InternalChecksFilter   string                      `json:"internalChecksFilter"`
	SeparateMajorMinor     bool                        `json:"separateMajorMinor"`
	SeparateMultipleMajor  bool                        `json:"separateMultipleMajor"`
	SeparateMinorPatch     bool                        `json:"separateMinorPatch"`
	PackageRules           []packageRule               `json:"packageRules"`
	CustomDatasources      map[string]customDatasource `json:"customDatasources,omitempty"`
	RespectLatest          bool                        `json:"respectLatest"`
	DependencyDashboard    bool                        `json:"dependencyDashboard"`
	ConfigMigration        bool                        `json:"configMigration"`
	OSVVulnerabilityAlerts bool                        `json:"osvVulnerabilityAlerts"`
	LogLevelRemap          []logLevel                  `json:"logLevelRemap"`
	HostRules              []hostRule                  `json:"hostRules,omitempty"`
}

// hostRule has Renovate ask a host, or not.
type hostRule struct {
	MatchHost string `json:"matchHost"`
	Enabled   bool   `json:"enabled"`
}

// logLevel has Renovate log the messages that match at another level.
type logLevel struct {
	MatchMessage string `json:"matchMessage"`
	NewLogLevel  string `json:"newLogLevel"`
}

type customManager struct {
	CustomType          string   `json:"customType"`
	FileFormat          string   `json:"fileFormat"`
	ManagerFilePatterns []string `json:"managerFilePatterns"`
	MatchStrings        []string `json:"matchStrings"`
}

// newestDatasource names the datasource that reads the newest version from a file. Its
// registry is that file's address.
const newestDatasource = "newest"

type customDatasource struct {
	Format string `json:"format"`
}

type packageRule struct {
	MatchDepTypes   []string `json:"matchDepTypes"`
	AllowedVersions string   `json:"allowedVersions,omitempty"`
	IgnoreUnstable  bool     `json:"ignoreUnstable"`
	// These have Renovate offer the newest version of each minor release's series, and
	// not only the newest of all.
	SeparateMajorMinor    bool `json:"separateMajorMinor,omitempty"`
	SeparateMultipleMajor bool `json:"separateMultipleMajor,omitempty"`
	SeparateMultipleMinor bool `json:"separateMultipleMinor,omitempty"`

	MinimumReleaseAge          string `json:"minimumReleaseAge"`
	MinimumReleaseAgeBehaviour string `json:"minimumReleaseAgeBehaviour"`
}

// query has Renovate read each package of PackagesFile as it stands. It names every field
// of asked, since Renovate refuses a query that does not name the ones it needs.
const query = `$.{"depName": depName, "depType": depType, "packageName": packageName, ` +
	`"datasource": datasource, "registryUrl": registryUrl, "versioning": versioning, ` +
	`"currentValue": currentValue, "currentDigest": currentDigest}`

// asked is a package as PackagesFile lists it, by the names Renovate gives its fields.
type asked struct {
	DepName       string `json:"depName"`
	DepType       string `json:"depType"`
	PackageName   string `json:"packageName"`
	Datasource    string `json:"datasource"`
	RegistryURL   string `json:"registryUrl,omitempty"`
	Versioning    string `json:"versioning,omitempty"`
	CurrentValue  string `json:"currentValue"`
	CurrentDigest string `json:"currentDigest,omitempty"`
}

// Ask returns what Renovate is asked about pins, each held to what rules, the update
// policy, says of it. A pin whose range the policy does not state may move to patches
// only. It fails when a registry that a package registers is refused.
func Ask(pins []Pin, rules *policy.Policy) (*Asked, error) {
	if err := refused(); err != nil {
		return nil, err
	}

	a := &Asked{
		pins: pins, sources: make([]source, len(pins)), unasked: make([]error, len(pins)),
		narrow: make([]bool, len(pins)), ranges: make([]string, len(pins)),
		dated: make([]bool, len(pins)),
	}
	of := map[string][]int{}

	if rules.Env.GoProxy != "" {
		var err error
		if a.proxies, err = policy.ModuleProxies(rules.Env.GoProxy); err != nil {
			return nil, fmt.Errorf("%s: %w", policy.GoProxy, err)
		}
	}

	for i := range pins {
		if pins[i].Follows != "" || pins[i].Elsewhere != "" {
			continue
		}

		a.sources[i], a.unasked[i] = sourceOf(&pins[i], rules, a.proxies)
		if a.unasked[i] == nil {
			of[a.sources[i].registry] = append(of[a.sources[i].registry], i)
		}
	}

	for _, registry := range slices.Sorted(maps.Keys(of)) {
		run, err := a.run(registry, of[registry], rules)
		if err != nil {
			return nil, err
		}

		a.Runs = append(a.Runs, run)
	}

	return a, nil
}

// within names the question of what pin i may move to, and beyond that of what is
// newer than it, whatever the policy says. Renovate's rules match a package by its
// depType, and its report gives that back.
func within(i int) string { return "pin " + strconv.Itoa(i) }

func beyond(i int) string { return "newer than pin " + strconv.Itoa(i) }

// Answer is what Renovate said when it was asked a Run.
type Answer struct {
	// Report is its report.json, and Log its log, a JSON object a line.
	Report, Log string
	// ExitCode is what it exited with.
	ExitCode int
	// Err is why it gave neither, or nil.
	Err error
}

// Found returns what answers, by registry, say of each pin, in the order Ask was given
// them, and what went wrong that is about no one pin. A pin no answer is about could not
// be looked up, and why says so.
func (a *Asked) Found(answers map[string]Answer) (found []pinsreport.Found, problems []string) {
	answered := map[string]*said{}
	refused := map[string]error{}

	for _, run := range a.Runs {
		answer, ok := answers[run.Registry]
		if !ok {
			refused[run.Registry] = errNotAsked

			continue
		}

		s, err := read(&answer)
		if err != nil {
			refused[run.Registry] = err

			continue
		}

		answered[run.Registry] = s

		for _, problem := range s.problems {
			problems = append(problems, run.Registry+": "+problem)
		}
	}

	found = make([]pinsreport.Found, len(a.pins))

	for i := range a.pins {
		registry := a.sources[i].registry

		switch {
		case a.pins[i].Follows != "":
			found[i].State = pinsreport.Follows
			found[i].Why = "it is written from " + a.pins[i].Follows
		case a.pins[i].Elsewhere != "":
			found[i].State, found[i].Why = pinsreport.Skipped, a.pins[i].Elsewhere
		case a.unasked[i] != nil:
			found[i].Why = a.unasked[i].Error()
		case refused[registry] != nil:
			found[i].Why = fmt.Sprintf("Renovate could not look up the pins of %s: %v", registry,
				refused[registry])
		default:
			found[i] = a.foundOf(i, answered[registry])
		}

		found[i].Pin = a.pins[i].Pin
	}

	return found, problems
}

// NpmRegistries returns the addresses of the npm registries at the host registry that its run
// asks, each once and each of which may want a token.
func (a *Asked) NpmRegistries(registry string) (addresses []string) {
	for i := range a.sources {
		from := &a.sources[i]
		if from.datasource != npm || from.registry != registry {
			continue
		}

		if address := cmp.Or(from.url, "https://"+registry); !slices.Contains(addresses, address) {
			addresses = append(addresses, address)
		}
	}

	return addresses
}

// Registries returns the hosts that the runs of a ask as registries, each true when it is
// asked about images. A Git server is none: git asks it.
func (a *Asked) Registries() map[string]bool {
	registries := map[string]bool{}

	for i := range a.sources {
		from := &a.sources[i]
		if from.registry == "" || from.datasource == gitTags || from.datasource == gitRefs {
			continue
		}

		for _, host := range a.Hosts(from.registry) {
			registries[host] = registries[host] || from.datasource == images
		}
	}

	return registries
}

// Hosts returns the hosts that the run of registry is meant to ask: registry itself, and for
// one of Go modules each module proxy that the policy names.
func (a *Asked) Hosts(registry string) []string {
	hosts := []string{registry}

	for i := range a.sources {
		if a.sources[i].datasource != modules || a.sources[i].registry != registry {
			continue
		}

		for _, host := range proxyHosts(a.proxies) {
			if !slices.Contains(hosts, host) {
				hosts = append(hosts, host)
			}
		}
	}

	return hosts
}

// barring returns rules with one that has Renovate ask nothing of each of hosts.
func barring(rules []hostRule, hosts []string) []hostRule {
	for _, host := range hosts {
		// An address and not a host alone, which would be every host below it too.
		bar := hostRule{MatchHost: "https://" + host + "/"}
		if !slices.Contains(rules, bar) {
			rules = append(rules, bar)
		}
	}

	return rules
}

// run returns what registry is asked about the pins at.
func (a *Asked) run(registry string, at []int, rules *policy.Policy) (Run, error) {
	config := configuration{
		EnabledManagers: []string{"custom.jsonata"},
		CustomManagers: []customManager{{
			CustomType: "jsonata", FileFormat: "json",
			ManagerFilePatterns: []string{PackagesFile}, MatchStrings: []string{query},
		}},
		InternalChecksFilter: "strict",
		// Of a package that GitHub or a download host refuses, or whose registry has a
		// certificate that is refused, Renovate reports only no-result. What the host
		// answered, or what is wrong with the certificate, it logs for debugging alone.
		LogLevelRemap: []logLevel{
			{MatchMessage: `/\bstatusCode=[45]\d\d\b/`, NewLogLevel: "info"},
			{MatchMessage: `/\bcode=` + refusedCertificate + `,/`, NewLogLevel: "info"},
		},
	}

	run := Run{Registry: registry}

	var packages []asked

	for _, i := range at {
		from, update := &a.sources[i], rules.For(&a.pins[i].Pin)

		days := rules.ReleaseAgeDays()
		if update.ReleaseAgeDays != nil {
			days = *update.ReleaseAgeDays
		}

		rule := packageRule{
			MatchDepTypes: []string{within(i)}, AllowedVersions: allowed(&a.pins[i], from, &update),
			IgnoreUnstable: !update.PreReleases, MinimumReleaseAge: strconv.Itoa(days) + " days",
			MinimumReleaseAgeBehaviour: policy.DateRequired,
		}
		if from.datasource == "custom."+newestDatasource {
			config.CustomDatasources = map[string]customDatasource{newestDatasource: {Format: "plain"}}
		}

		// What waits for want of a date is offered all the same, so that it is named.
		if from.undated || update.Undated {
			rule.MinimumReleaseAgeBehaviour = policy.DateOptional
		}

		a.dated[i] = from.undated && from.datasource != images && days > 0 && !update.Undated

		// Nothing here can tell that an image is too new, so apply, which reads its build
		// date, is given older ones to fall back on.
		if from.datasource == images {
			rule.SeparateMajorMinor = true
			rule.SeparateMultipleMajor, rule.SeparateMultipleMinor = true, true
		}

		question := asked{
			DepName: a.pins[i].Named(), DepType: within(i), PackageName: from.name,
			Datasource: from.datasource, RegistryURL: from.url, Versioning: from.versioning,
			CurrentValue: from.value, CurrentDigest: from.digest,
		}
		if from.datasource == images && update.AllowedVersions == "" {
			question.Versioning = cmp.Or(patchVersioning(from.value), from.versioning)
		}

		config.HostRules = barring(config.HostRules, from.barred)

		config.PackageRules = append(config.PackageRules, rule)
		packages = append(packages, question)
		a.ranges[i], a.narrow[i] = update.AllowedVersions, rule.AllowedVersions != ""

		if a.narrow[i] {
			rule.MatchDepTypes, rule.AllowedVersions = []string{beyond(i)}, ""
			config.PackageRules = append(config.PackageRules, rule)

			question.DepType, question.Versioning = beyond(i), from.versioning
			packages = append(packages, question)
		}
	}

	for _, file := range []struct {
		to   *string
		from any
	}{{&run.Config, config}, {&run.Packages, packages}} {
		text, err := json.MarshalIndent(file.from, "", "  ")
		if err != nil {
			return Run{}, fmt.Errorf("write what Renovate is asked of %s: %w", registry, err)
		}

		*file.to = string(text) + "\n"
	}

	return run, nil
}
