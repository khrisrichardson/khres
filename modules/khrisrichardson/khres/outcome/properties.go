// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome

import (
	"errors"
	"fmt"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

// The properties of a run that say what its SARIF fields have no place for. A
// check gives those it knows, and a reader takes one that is missing as not
// known.
const (
	// Nonce is a value its caller made for this one run, which the check repeats.
	Nonce = "nonce"
	// ImageDigest is the digest of the container image the check's tool ran in.
	ImageDigest = "imageDigest"
	// Seed is the random number a test run was started with, so that it can be
	// repeated.
	Seed = "seed"
	// Counts is how much a check read, by what it counts, when it read nothing it
	// can name, such as the text of a commit message. Inputs it can name are
	// artifacts instead.
	Counts = "counts"
)

// Property gives run the property name, one of those above, as value.
func Property(run *sarif.Run, name string, value any) {
	if run.Properties == nil {
		run.Properties = sarif.NewPropertyBag()
	}

	run.Properties.Add(name, value)
}

// Repeat has run repeat nonce, what its caller made for this one run, when the
// caller gave any. It shows a new run only of a check that gives it too to the
// step that judges, which Dagger then runs again rather than answer from its
// cache.
func Repeat(run *sarif.Run, nonce string) {
	if nonce != "" {
		Property(run, Nonce, nonce)
	}
}

// Answers returns an error unless run repeats nonce, the value its reader made
// for this one run, so that a receipt of an earlier run is not taken for this
// one's.
func Answers(run *sarif.Run, nonce string) error {
	if nonce == "" {
		return errors.New("no nonce was made for this run, so nothing shows a receipt is its own")
	}

	if run == nil || run.Properties == nil {
		return errors.New("the receipt repeats no nonce, so nothing shows it is this run's")
	}

	switch got := run.Properties.Properties[Nonce]; got {
	case nonce:
		return nil
	case nil:
		return errors.New("the receipt repeats no nonce, so nothing shows it is this run's")
	default:
		return fmt.Errorf("the receipt repeats the nonce %v, not %s: it is another run's", got, nonce)
	}
}
