// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"hash/fnv"
	"strconv"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

// shuffleProperty is the property of a run that holds the seed of the order its
// tests ran in.
const shuffleProperty = "shuffle"

// shuffleFlag gives go test the seed of the order to run each package's tests in.
const shuffleFlag = "-shuffle="

// seed returns the seed for the tests of a source with digest: the same source
// always runs in one order, so a run of it again says the same, and a change to it
// brings another.
func seed(digest string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(digest))

	return strconv.FormatUint(uint64(h.Sum32()), 10)
}

// repeatable ends the message of each of results that the order of the tests can
// decide, a failing test or a package that failed with none, with how to run the tests
// in that order again.
func repeatable(results []*sarif.Result, seed string) {
	for _, r := range results {
		if *r.RuleID != ruleFailingTest && *r.RuleID != rulePackageFailure {
			continue
		}

		r.WithMessage(sarif.NewTextMessage(
			*r.Message.Text + "\nrun the tests in this order again with " + shuffleFlag + seed))
	}
}
