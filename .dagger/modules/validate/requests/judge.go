// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package requests

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Why a case shows nothing.
var (
	errNotRun  = errors.New("it did not run")
	errEnded   = errors.New("it did not end as it must")
	errUnasked = errors.New("no such request was recorded")
)

// Case is a command, how it must end, and what it must be seen to ask.
type Case struct {
	// Name says what is run, and on what.
	Name string
	// Args are the arguments of the Dagger CLI.
	Args []string
	// Fails says that the command must fail, and Says what it must print either way, so
	// that it ends as it does for the reason planted and no other.
	Fails bool
	Says  string
	// Host is a host it must be seen to ask, in a request that names About.
	Host, About string
	// Unlisted says that nothing tells the command which modules are private, so that it
	// sends their names, which is then no fault.
	Unlisted bool
}

// Ended is how a case's command ended.
type Ended struct {
	// Began is when it was started. What was asked from then until the next one began is
	// its own.
	Began time.Time
	// Status is its exit status, and Output what it printed.
	Status int
	Output string
}

// Of returns the directory of the module whose function c calls.
func (c *Case) Of() string {
	at := slices.IndexFunc(c.Args, func(arg string) bool {
		return strings.HasPrefix(arg, Modules+"/")
	})
	if at < 0 {
		return ""
	}

	return strings.TrimPrefix(c.Args[at], Modules+"/")
}

// Seen is what was recorded of a case.
type Seen struct {
	Case

	// Requests is how many requests it made, and Named how many of them named a private
	// module to a host that is not its own.
	Requests, Named int
}

// Leak is a request that sent the name of a private module to a host not its own.
type Leak struct {
	Request

	// Case is the name of the case that made it, and Of the module whose function it called.
	Case, Of string
}

// String says who sent what to where.
func (l *Leak) String() string {
	sent := l.Method + " " + l.URL
	if l.Body != "" {
		sent += " with " + l.Body
	}

	return fmt.Sprintf("%s: %s was sent the name of a private module: %s", l.Case, l.Host, sent)
}

// Judge returns what all, the requests recorded, in the order they began, show of each of
// cases, in the order they ran, by how each ended. leaks are the names sent by a case that
// was told they are private. The error says why some case shows nothing: it did not end as
// it must, or did not ask what it must be seen to.
func Judge(cases []Case, ended map[string]Ended, all []Request) ([]Seen, []Leak, error) {
	var (
		seen   = make([]Seen, len(cases))
		leaks  []Leak
		faults []error
	)

	for i := range cases {
		c := &cases[i]
		seen[i].Case = *c

		how, ok := ended[c.Name]
		if !ok {
			faults = append(faults, fmt.Errorf("%s: %w", c.Name, errNotRun))

			continue
		}

		own := between(all, how.Began, nextBegan(cases[i+1:], ended))
		seen[i].Requests = len(own)

		for j := range own {
			if !own[j].names(Private) || own[j].private() {
				continue
			}

			seen[i].Named++

			if !c.Unlisted {
				leaks = append(leaks, Leak{Request: own[j], Case: c.Name, Of: c.Of()})
			}
		}

		faults = append(faults, c.shows(&how, own))
	}

	return seen, leaks, errors.Join(faults...)
}

// nextBegan returns when the first of cases that ran began, or the zero time.
func nextBegan(cases []Case, ended map[string]Ended) time.Time {
	for i := range cases {
		if how, ok := ended[cases[i].Name]; ok {
			return how.Began
		}
	}

	return time.Time{}
}

// between returns those of all that began at from or later, and before to unless it is zero.
func between(all []Request, from, to time.Time) []Request {
	var in []Request

	for i := range all {
		if !all[i].At.Before(from) && (to.IsZero() || all[i].At.Before(to)) {
			in = append(in, all[i])
		}
	}

	return in
}

// ending is how much of the end of what a case printed is given with why it shows nothing.
const ending = 1000

// shows returns why c, which ended as how says and made the requests own, shows nothing.
func (c *Case) shows(how *Ended, own []Request) error {
	if (how.Status != 0) != c.Fails || !strings.Contains(how.Output, c.Says) {
		return fmt.Errorf("%s: %w: its exit status is %d, and it is to say %q, where it ends:\n%s",
			c.Name, errEnded, how.Status, c.Says, how.Output[max(0, len(how.Output)-ending):])
	}

	if !slices.ContainsFunc(own, func(r Request) bool {
		return r.Host == c.Host && r.names(c.About)
	}) {
		return fmt.Errorf("%s: %w: one to %s that names %s", c.Name, errUnasked, c.Host, c.About)
	}

	return nil
}
