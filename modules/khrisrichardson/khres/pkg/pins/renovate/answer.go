// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package renovate

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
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

// ended is the line of Renovate's log that says how it ended.
type ended struct {
	Message string `json:"msg"`
	// Result is empty when it did all it was asked, or what stopped it, as
	// external-host-error. Its command exits 0 all the same.
	Result   string `json:"result"`
	ExitCode int    `json:"exitCode"`
}

const (
	// finished is the message of the line ended is.
	finished = "Repository finished"
	// undated starts the notice that a registry gives no release times, which is asked
	// for only where that is known.
	undated = "Some release(s) did not have a releaseTimestamp"
)

// read returns what answer says of each question, by its depType, and what went wrong
// that is about none. It fails when Renovate did not do all it was asked.
func read(answer *Answer) (deps map[string]*dependency, problems []string, err error) {
	if answer.Err != nil {
		return nil, nil, answer.Err
	}

	if err := completed(answer.Log); err != nil {
		return nil, nil, err
	}

	var d document
	if err := json.Unmarshal([]byte(answer.Report), &d); err != nil {
		return nil, nil, fmt.Errorf("read its report: %w", err)
	}

	deps, logged := map[string]*dependency{}, d.Problems

	for _, repository := range d.Repositories {
		logged = append(logged, repository.Problems...)

		for _, files := range repository.PackageFiles {
			for _, file := range files {
				for _, dep := range file.Deps {
					if deps[dep.DepType] != nil {
						return nil, nil, fmt.Errorf("its report answers for %s twice", dep.DepName)
					}

					deps[dep.DepType] = dep
				}
			}
		}
	}

	for _, p := range logged {
		if strings.HasPrefix(p.Message, undated) {
			continue
		}

		says := p.Message
		if p.Err.Message != "" {
			says += ": " + p.Err.Message
		}

		problems = append(problems, says)
	}

	return deps, problems, nil
}

// completed returns why log does not say that Renovate did all it was asked, or nil.
func completed(log string) error {
	for line := range strings.Lines(log) {
		var e ended
		if json.Unmarshal([]byte(line), &e) != nil || e.Message != finished {
			continue
		}

		if e.Result != "" || e.ExitCode != 0 {
			return fmt.Errorf("it stopped with %s, exit code %d", e.Result, e.ExitCode)
		}

		return nil
	}

	return errors.New("its log does not say that it finished")
}

// foundOf returns what deps, the answers of its registry, say of pin i.
func (a *Asked) foundOf(i int, deps map[string]*dependency) pinsreport.Found {
	f, err := a.answered(i, deps[within(i)])
	if err != nil {
		return pinsreport.Found{Why: err.Error()}
	}

	if f.State == pinsreport.Moves {
		if why := barred(&a.pins[i], f.To.Version); why != "" {
			f.State, f.Why = pinsreport.Held, why
		}
	}

	f.Young = slices.DeleteFunc(f.Young, func(to marker.Pin) bool {
		return barred(&a.pins[i], to.Version) != ""
	})

	if !a.narrow[i] {
		return f
	}

	newer, err := a.answered(i, deps[beyond(i)])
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

// answered returns what dep, Renovate's answer to one question about pin i, says of it.
func (a *Asked) answered(i int, dep *dependency) (pinsreport.Found, error) {
	from := &a.sources[i]

	switch {
	case dep == nil:
		return pinsreport.Found{}, errors.New("no answer of Renovate's is about it")
	case len(dep.Warnings) > 0:
		return pinsreport.Found{}, errors.New(dep.Warnings[0].Message)
	case dep.SkipReason != "":
		return pinsreport.Found{}, fmt.Errorf("skipped by Renovate: %s", dep.SkipReason)
	case dep.CurrentValue != from.value || dep.CurrentDigest != from.digest:
		return pinsreport.Found{}, fmt.Errorf("read by Renovate at %q, digest %q",
			dep.CurrentValue, dep.CurrentDigest)
	case len(dep.Updates) > 1 && from.datasource != images:
		return pinsreport.Found{}, fmt.Errorf("offered %d versions, want one", len(dep.Updates))
	case len(dep.Updates) == 0:
		return pinsreport.Found{State: pinsreport.Current, Withdrawn: dep.Deprecation}, nil
	}

	return a.offered(i, dep.Updates), nil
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
