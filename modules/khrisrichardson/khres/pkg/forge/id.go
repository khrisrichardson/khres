// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package forge

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ID names an issue: the repository whose tracker keeps it, and its ID there.
type ID struct {
	// Repository is the tracker's repository, such as github.com/owner/name.
	Repository string
	// Issue is the forge's number, such as 250, or the ID of an issue kept as a
	// file in the repository, such as PROJ-12, in upper case.
	Issue string
}

// The forms an issue is written in.
var (
	numbered = regexp.MustCompile(`^([\w.-]+(?:/[\w.-]+)+)?#([1-9]\d*)$`)
	prefixed = regexp.MustCompile(`^[A-Za-z][A-Za-z\d]*-[1-9]\d*(?:\.[1-9]\d*)*$`)
	address  = regexp.MustCompile(
		`^https://([a-z\d.-]+(?::\d+)?(?:/[\w.-]+){2,}?)(?:/-)?/issues/([1-9]\d*)$`)
)

// ParseID returns the issue s names in a text of repository, such as
// github.com/owner/name. It reads the forms forges link and trackers write:
//
//	#250
//	owner/name#12
//	https://github.com/dagger/dagger/issues/11072
//	PROJ-12
//
// The first and the last name an issue of repository itself, and the second one
// of another repository of the same forge.
func ParseID(s, repository string) (ID, error) {
	if m := numbered.FindStringSubmatch(s); m != nil {
		if m[1] == "" {
			return ID{Repository: repository, Issue: m[2]}, nil
		}

		host, _, _ := strings.Cut(repository, "/")

		return ID{Repository: host + "/" + m[1], Issue: m[2]}, nil
	}

	if m := address.FindStringSubmatch(s); m != nil {
		return ID{Repository: m[1], Issue: m[2]}, nil
	}

	if prefixed.MatchString(s) {
		return ID{Repository: repository, Issue: strings.ToUpper(s)}, nil
	}

	return ID{}, fmt.Errorf("%q names no issue: want #250, owner/name#12, an issue's URL, "+
		"or the ID of one kept as a file, such as PROJ-12", s)
}

// String returns the issue with its repository, such as
// github.com/owner/name#250.
func (id ID) String() string { return id.Repository + "#" + id.Issue }

// compare orders issues by repository, then by the prefix of their IDs, then by
// number, so #99 comes before #100.
func compare(a, b ID) int {
	if c := cmp.Compare(a.Repository, b.Repository); c != 0 {
		return c
	}

	prefixA, numberA := split(a.Issue)
	prefixB, numberB := split(b.Issue)

	return cmp.Or(cmp.Compare(prefixA, prefixB), cmp.Compare(numberA, numberB),
		cmp.Compare(a.Issue, b.Issue))
}

// split returns the prefix of issue, an ID's, "" for a forge's number, and the
// number after it.
func split(issue string) (prefix string, number int) {
	if i := strings.LastIndex(issue, "-"); i >= 0 {
		prefix, issue = issue[:i], issue[i+1:]
	}

	issue, _, _ = strings.Cut(issue, ".")
	// The forms admit digits alone here; a number too large to hold sorts last.
	number, _ = strconv.Atoi(issue)

	return prefix, number
}
