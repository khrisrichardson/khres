// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package renovate

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// document is what is read of Renovate's report.json.
type document struct {
	Problems     []problem `json:"problems"`
	Repositories map[string]struct {
		Problems     []problem `json:"problems"`
		PackageFiles map[string][]struct {
			Deps []*dependency `json:"deps"`
		} `json:"packageFiles"`
	} `json:"repositories"`
}

type problem struct {
	Message string `json:"msg"`
	Err     struct {
		Message string `json:"message"`
	} `json:"err"`
}

type dependency struct {
	DepName       string `json:"depName"`
	DepType       string `json:"depType"`
	CurrentValue  string `json:"currentValue"`
	CurrentDigest string `json:"currentDigest"`

	SkipReason  string   `json:"skipReason"`
	Deprecation string   `json:"deprecationMessage"`
	Updates     []update `json:"updates"`
	Warnings    []struct {
		Message string `json:"message"`
	} `json:"warnings"`
}

type update struct {
	NewValue         string   `json:"newValue"`
	NewDigest        string   `json:"newDigest"`
	ReleaseTimestamp string   `json:"releaseTimestamp"`
	PendingChecks    bool     `json:"pendingChecks"`
	PendingVersions  []string `json:"pendingVersions"`
}

// line is a line of Renovate's log.
type line struct {
	problem

	// Result, on the line that says how Renovate ended, is empty when it did all it was
	// asked, or what stopped it, as external-host-error. Its command exits 0 all the same.
	Result   string `json:"result"`
	ExitCode int    `json:"exitCode"`
	// Hostname, on the line of a request to an internal address, is the host it asked.
	Hostname string `json:"hostname"`
}

const (
	// finished is the message of the line that says how Renovate ended.
	finished = "Repository finished"
	// stopper is the message of the line that says which registry stopped it, and
	// crashed of the one that says why one package was not looked up.
	stopper, crashed = "Host error", "lookupUpdates error"
	// undated starts the notice that a registry gives no release times, which is asked
	// for only where that is known.
	undated = "Some release(s) did not have a releaseTimestamp"
	// internal starts the notice of a request to an internal address, as a registry of a
	// private network has, which Renovate makes all the same. InternalHosts names them.
	internal = "HTTP request to an internal host"
)

// noDate is why a pin waits for a version whose age nobody can tell.
const noDate = "its source gives no release date, so its age is unknown, and no rule of the " +
	"update policy lets it move without one, by minimumReleaseAgeBehaviour: " +
	policy.DateOptional

// refusal matches what Renovate logs of a request that a server refused, as
//
//	GET https://example.com/VERSION = (code=ERR_NON_2XX_3XX_RESPONSE, statusCode=429 …)
var refusal = regexp.MustCompile(`^([A-Z]+ \S+) = \(.*\bstatusCode=(\d+)`)

// refusedCertificate matches each code that Node.js gives a certificate it refuses.
const refusedCertificate = `(?:[A-Z_]*(?:CERT|SIGNATURE)[A-Z_]*|INVALID_CA|INVALID_PURPOSE)`

// untrusted matches what Renovate logs of a request to a server whose certificate it refuses,
// as
//
//	GET https://example.com/v2/ = (code=CERT_HAS_EXPIRED, statusCode=-1 …)
var untrusted = regexp.MustCompile(`^([A-Z]+ \S+) = \(code=(` + refusedCertificate + `),`)

// wrongWith returns what is wrong with a certificate that Node.js refuses with code.
func wrongWith(code string) string {
	switch code {
	case "ERR_TLS_CERT_ALTNAME_INVALID":
		return "is for another name"
	case "CERT_HAS_EXPIRED":
		return "has expired"
	case "CERT_NOT_YET_VALID":
		return "is not valid yet"
	case "DEPTH_ZERO_SELF_SIGNED_CERT", "SELF_SIGNED_CERT_IN_CHAIN", "UNABLE_TO_GET_ISSUER_CERT",
		"UNABLE_TO_GET_ISSUER_CERT_LOCALLY", "UNABLE_TO_VERIFY_LEAF_SIGNATURE":
		return "is of an authority that is not trusted"
	}

	return "is refused"
}

// said is what Renovate said of the pins of one registry.
type said struct {
	// deps are its answers, by the depType of each question.
	deps map[string]*dependency
	// problems are what went wrong that is about no one question.
	problems []string
	// failures are the requests of the registry that failed, and why, in their order.
	failures []string
}

// failure returns the failed request that names the package name, or nothing. When none
// does, as none to GitHub's API does, it returns the first of all and says so. A request for
// an npm package with a scope has the slash after it escaped.
func (s *said) failure(name string) string {
	escaped := strings.ReplaceAll(name, "/", "%2F")

	for _, failed := range s.failures {
		if strings.Contains(failed, name) || strings.Contains(failed, escaped) {
			return failed
		}
	}

	if len(s.failures) > 0 {
		return "the first request to its registry that failed: " + s.failures[0]
	}

	return ""
}

// read returns what answer says. It fails when Renovate did not do all it was asked.
func read(answer *Answer) (*said, error) {
	if answer.Err != nil {
		return nil, answer.Err
	}

	failures, err := completed(answer.Log)
	if err != nil {
		return nil, err
	}

	// It exits with 1 when it logged an error, and an error about one package leaves the
	// others looked up. Any other code or cause leaves what it says in doubt.
	if answer.ExitCode != 0 && (answer.ExitCode != 1 || !strings.Contains(answer.Log, crashed)) {
		return nil, fmt.Errorf("it exited with code %d", answer.ExitCode)
	}

	var d document
	if err := json.Unmarshal([]byte(answer.Report), &d); err != nil {
		return nil, fmt.Errorf("read its report: %w", err)
	}

	s, logged := &said{deps: map[string]*dependency{}, failures: failures}, d.Problems

	for _, repository := range d.Repositories {
		logged = append(logged, repository.Problems...)

		for _, files := range repository.PackageFiles {
			for _, file := range files {
				for _, dep := range file.Deps {
					if s.deps[dep.DepType] != nil {
						return nil, fmt.Errorf("its report answers for %s twice", dep.DepName)
					}

					s.deps[dep.DepType] = dep
				}
			}
		}
	}

	s.problems = wrong(logged)

	return s, nil
}

// wrong returns what each of logged says went wrong, without the notices of a request that
// was made or a date that was not given.
func wrong(logged []problem) (problems []string) {
	for _, p := range logged {
		if strings.HasPrefix(p.Message, undated) || strings.HasPrefix(p.Message, internal) {
			continue
		}

		says := p.Message
		if p.Err.Message != "" {
			says += ": " + p.Err.Message
		}

		problems = append(problems, says)
	}

	return problems
}

// InternalHosts returns each host at an internal address that answers, by registry, say was
// asked and nothing permitted, with the registry it was asked for, in the order of a.Runs. A
// run that permits its own registry names only others, as one that the registry redirects
// to or that issues its tokens.
func (a *Asked) InternalHosts(answers map[string]Answer) []string {
	var hosts []string

	for i := range a.Runs {
		registry := a.Runs[i].Registry

		for text := range strings.Lines(answers[registry].Log) {
			var l line
			if json.Unmarshal([]byte(text), &l) != nil || !strings.HasPrefix(l.Message, internal) {
				continue
			}

			says := registry + " led to " + cmp.Or(l.Hostname, "a host with no name")
			if !slices.Contains(hosts, says) {
				hosts = append(hosts, says)
			}
		}
	}

	return hosts
}

// completed returns the requests that log says failed. It fails when log does not say that
// Renovate did all it was asked, with what stopped it.
func completed(log string) (failures []string, err error) {
	stopped := ""

	for text := range strings.Lines(log) {
		var l line
		if json.Unmarshal([]byte(text), &l) != nil {
			continue
		}

		at := refusal.FindStringSubmatch(l.Message)
		certificate := untrusted.FindStringSubmatch(l.Message)

		switch {
		case len(at) > 2:
			failures = append(failures, at[1]+" was answered with status "+at[2])
		case len(certificate) > 2:
			failures = append(failures, fmt.Sprintf("%s: the certificate of the server that "+
				"answered %s (%s)", certificate[1], wrongWith(certificate[2]), certificate[2]))
		case l.Message == crashed:
			failures = append(failures, strings.TrimSpace(l.Err.Message))
		case l.Message == stopper:
			stopped = ": " + l.Err.Message
		case l.Message != finished:
		case l.Result != "" || l.ExitCode != 0:
			return nil, fmt.Errorf("it stopped with %s, exit code %d%s", l.Result, l.ExitCode, stopped)
		default:
			return failures, nil
		}
	}

	return nil, errors.New("its log does not say that it finished")
}

// foundOf returns what its registry said of pin i.
func (a *Asked) foundOf(i int, s *said) pinsreport.Found {
	f, err := a.answered(i, s, within(i))
	if err != nil {
		return pinsreport.Found{Why: err.Error()}
	}

	if f.State == pinsreport.Moves {
		switch why := barred(&a.pins[i], f.To.Version); {
		case why != "":
			f.State, f.Why = pinsreport.Held, why
		case a.dated[i]:
			f.State, f.Why, f.Undated = pinsreport.Held, noDate, true
			f.Young = append(f.Young, f.To)
		}
	}

	f.Young = slices.DeleteFunc(f.Young, func(to marker.Pin) bool {
		return barred(&a.pins[i], to.Version) != ""
	})

	if !a.narrow[i] {
		return f
	}

	newer, err := a.answered(i, s, beyond(i))
	if err != nil {
		return pinsreport.Found{Why: "what the update policy holds back is unknown: " + err.Error()}
	}

	// The policy keeps the pin from these whatever their age.
	newer.Young = nil
	why := cmp.Or(barred(&a.pins[i], newer.To.Version), kept(a.ranges[i]))

	switch {
	case f.State == pinsreport.Current && newer.State == pinsreport.Moves:
		newer.State, newer.Why, newer.Older = pinsreport.Held, why, nil

		return newer
	case f.State == pinsreport.Current:
		return newer
	case newer.State != pinsreport.Current && newer.To != f.To && newer.To.Version != f.Newer:
		f.Waits = &pinsreport.Waits{To: newer.To, Why: why}
	}

	return f
}

// unasked is Renovate's reason to skip a package on GitHub when it has no token.
const unasked = "github-token-required"

// answered returns what Renovate's answer to question, one about pin i, says of it.
func (a *Asked) answered(i int, s *said, question string) (pinsreport.Found, error) {
	from, dep := &a.sources[i], s.deps[question]
	unread := func(why string) error {
		if failed := s.failure(from.name); failed != "" {
			why += ": " + failed
		}

		return errors.New(why)
	}

	switch {
	case dep == nil:
		return pinsreport.Found{}, errors.New("no answer of Renovate's is about it")
	case len(dep.Warnings) > 0:
		return pinsreport.Found{}, unread(dep.Warnings[0].Message)
	case dep.SkipReason == unasked:
		return pinsreport.Found{}, errors.New("asked of GitHub only with a token, and there is none")
	case dep.SkipReason != "":
		return pinsreport.Found{}, unread("skipped by Renovate: " + dep.SkipReason)
	case dep.CurrentValue != from.value || dep.CurrentDigest != from.digest:
		return pinsreport.Found{}, fmt.Errorf("read by Renovate at %q, digest %q",
			dep.CurrentValue, dep.CurrentDigest)
	case from.datasource != images && movedTag(dep) != "":
		return pinsreport.Found{}, fmt.Errorf("%s now names commit %s, and the pin has %s: its "+
			"publisher moved the tag, or the pin was never of it", from.value, movedTag(dep), from.digest)
	case len(dep.Updates) > 1 && from.datasource != images:
		return pinsreport.Found{}, fmt.Errorf("offered %d versions, want one", len(dep.Updates))
	case len(dep.Updates) == 0:
		return pinsreport.Found{State: pinsreport.Current, Withdrawn: dep.Deprecation}, nil
	}

	return a.offered(i, dep.Updates), nil
}

// movedTag returns the commit that the Git tag dep is at names now, when that is another
// than its own and newer versions are offered beside it, or nothing. Offered alone, it is
// for apply to refuse, which reads the tag itself.
func movedTag(dep *dependency) string {
	if len(dep.Updates) < 2 {
		return ""
	}

	for i := range dep.Updates {
		u := &dep.Updates[i]
		if u.NewValue == dep.CurrentValue && u.NewDigest != "" && u.NewDigest != dep.CurrentDigest {
			return u.NewDigest
		}
	}

	return ""
}

// offered returns what updates, one or more versions newer than pin i from the oldest,
// say of it: it moves to the newest that does not wait.
func (a *Asked) offered(i int, updates []update) pinsreport.Found {
	pin := &a.pins[i].Pin
	last := len(updates) - 1

	at := last
	for at > 0 && updates[at].PendingChecks {
		at--
	}

	if updates[at].PendingChecks {
		at = last
	}

	u := &updates[at]
	f := pinsreport.Found{
		State: pinsreport.Moves, To: movedTo(pin, u), Published: u.ReleaseTimestamp,
	}

	if n := len(u.PendingVersions); n > 0 {
		f.Newer = u.PendingVersions[n-1]
	}

	for _, version := range u.PendingVersions {
		f.Young = append(f.Young, movedTo(pin, &update{NewValue: version}))
	}

	switch {
	case f.To == *pin:
		return pinsreport.Found{State: pinsreport.Current}
	case u.PendingChecks:
		f.State, f.Why = pinsreport.Held, "it was released too recently"
		if u.ReleaseTimestamp == "" {
			f.Why = noDate
		}

		f.Young = append(f.Young, f.To)

		return f
	case at < last:
		f.Newer = updates[last].NewValue
	}

	for j := range updates[:at] {
		if !updates[j].PendingChecks {
			f.Older = append(f.Older, movedTo(pin, &updates[j]))
		}
	}

	return f
}

// movedTo returns p at the version u offers. A commit with no version beside it moves to
// the commit of the newer tag.
func movedTo(p *marker.Pin, u *update) marker.Pin {
	to := *p
	_, to.Digest, _ = strings.Cut(u.NewDigest, ":")

	if to.Digest == "" {
		to.Digest = u.NewDigest
	}

	switch p.Digest {
	case "":
		to.Digest = ""
	case p.Version:
		to.Version = to.Digest

		return to
	}

	if u.NewValue != "" {
		to.Version = u.NewValue
	}

	return to
}
