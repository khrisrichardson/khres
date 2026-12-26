// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package suppression judges the reason a comment gives for silencing a linter,
// where that comment is meant to be removed later.
//
// Such a reason says any of pending:, owner: and exp:, and must then say all
// three: what it waits for, who removes it, and the last day it may stay, as in
// pending: #123 owner:name exp:2027-03-01. It knows no linter: its caller finds
// the comments, and gives it the reason of each.
package suppression

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// The rules of what is wrong with a temporary suppression.
const (
	// PendingUnstated is one that does not say what it waits for, who removes it
	// or by when.
	PendingUnstated = "suppression-pending-unstated"
	// Expired is one past its date.
	Expired = "suppression-expired"
)

// pendingKeys are what the reason of a temporary suppression must say: what it
// waits for, who removes it, and the last day it may stay, in the form Trivy's
// .trivyignore has for it, exp:2027-03-01.
var pendingKeys = []string{"pending", "owner", "exp"}

// pendingField matches one of pendingKeys in a reason, with its value.
var pendingField = regexp.MustCompile(`(?:^|\s)(` + strings.Join(pendingKeys, "|") + `):\s*(\S*)`)

// Fault returns what is wrong on today with reason, a suppression's, if it is of
// a temporary one, and whether anything is. Any one of pending:, owner: and exp:
// says it is temporary. It cannot tell that a reason with none of them is.
func Fault(reason string, today time.Time) (rule, message string, faulty bool) {
	said := map[string]string{}
	for _, m := range pendingField.FindAllStringSubmatch(reason, -1) {
		said[m[1]] = m[2]
	}

	if len(said) == 0 {
		return "", "", false
	}

	var lacks []string

	for _, k := range pendingKeys {
		if said[k] == "" {
			lacks = append(lacks, k+":")
		}
	}

	if len(lacks) > 0 {
		return PendingUnstated, fmt.Sprintf("a temporary suppression says what it waits for, who "+
			"removes it and by when, as in pending: #123 owner:name exp:2027-03-01: this one lacks %s",
			strings.Join(lacks, " and ")), true
	}

	last, err := time.Parse(time.DateOnly, said["exp"])
	if err != nil {
		return PendingUnstated, fmt.Sprintf(
			"exp:%s is not a date such as exp:2027-03-01", said["exp"]), true
	}

	if !today.Before(last.AddDate(0, 0, 1)) {
		return Expired, fmt.Sprintf("this suppression expired on %s, pending %s: %s removes it",
			said["exp"], said["pending"], said["owner"]), true
	}

	return "", "", false
}
