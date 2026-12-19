// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release

import (
	"slices"
	"strings"
	"testing"
)

// The trailers of a message written as this repository's are, and those of
// messages that break the grammar each in one way. Each case gives what git
// interpret-trailers --parse prints for its message.
const (
	signed     = "Signed-off-by: A Person <a.person@example.com>"
	coAuthored = "Co-Authored-By: Another One 5.5 <another@example.com>"
	botSignOff = "Signed-off-by: upgrades[bot] <1+upgrades[bot]@users.noreply.github.com>"
	reason     = "Decision-Reason: the check moved to the release package"
	link       = "Link: issue:#276"
	urlLink    = "Link: https://github.com/owner/name/issues/276"
)

// CheckTrailers admits a message whose trailers git reads and the grammar
// knows, and refuses one with an unknown key, a person without an address, a
// claim or Link that names no issue, or a trailer outside the last paragraph.
func TestCheckTrailers(t *testing.T) {
	for _, tc := range []struct {
		name, message, parsed string
		ok                    bool
	}{
		{
			"well formed",
			"feat: add a check\n\nThe body.\n\nPart of #234.\n\n" + signed + "\n" + coAuthored + "\n",
			signed + "\n" + coAuthored + "\n",
			true,
		},
		{
			"a bot's sign-off",
			"chore: move a pin\n\nThe body.\n\n" + botSignOff + "\n",
			botSignOff + "\n",
			true,
		},
		{
			"a decision's reason and link",
			"docs: change a decision\n\nThe body.\n\n" + reason + "\n" + link + "\n" + signed + "\n",
			reason + "\n" + link + "\n" + signed + "\n",
			true,
		},
		{
			"a claim",
			"fix: mend it\n\nThe body.\n\nCloses: issue:#7\n" + signed + "\n",
			"Closes: issue:#7\n" + signed + "\n",
			true,
		},
		{
			"two claims, one's issue a prefix of the other's",
			"fix: mend them\n\nThe body.\n\nCloses: issue:#12\nCloses: issue:#1\n" + signed + "\n",
			"Closes: issue:#12\nCloses: issue:#1\n" + signed + "\n",
			true,
		},
		{
			"keys in another case",
			"fix: mend it\n\nThe body.\n\nsigned-off-by: A Person <a.person@example.com>\n",
			"signed-off-by: A Person <a.person@example.com>\n",
			true,
		},
		{
			"an unknown key",
			"fix: mend it\n\nThe body.\n\nReviewed-by: A Person <a.person@example.com>\n" + signed + "\n",
			"Reviewed-by: A Person <a.person@example.com>\n" + signed + "\n",
			false,
		},
		{
			"a sign-off without an address",
			"fix: mend it\n\nThe body.\n\nSigned-off-by: someone\n",
			"Signed-off-by: someone\n",
			false,
		},
		{
			"a co-author without a name",
			"fix: mend it\n\nThe body.\n\n" + signed + "\nCo-Authored-By: <another@example.com>\n",
			signed + "\nCo-Authored-By: <another@example.com>\n",
			false,
		},
		{
			"a claim naming no issue",
			"fix: mend it\n\nThe body.\n\nFixes: the bug\n" + signed + "\n",
			"Fixes: the bug\n" + signed + "\n",
			false,
		},
		{
			"a link holding a URL",
			"docs: change a decision\n\nThe body.\n\n" + reason + "\n" + urlLink + "\n" + signed + "\n",
			reason + "\n" + urlLink + "\n" + signed + "\n",
			false,
		},
		{
			"a link to another repository's issue",
			"docs: change a decision\n\nThe body.\n\n" + reason +
				"\nLink: issue:github.com/owner/name#276\n" + signed + "\n",
			reason + "\nLink: issue:github.com/owner/name#276\n" + signed + "\n",
			false,
		},
		{
			"a co-author in the body's middle",
			"fix: mend it\n\nThe body,\n" + coAuthored + "\nand more of it.\n\n" + signed + "\n",
			signed + "\n",
			false,
		},
		{
			"trailers in a paragraph before the last",
			"docs: change a decision\n\nThe body.\n\n" + reason + "\n" + link + "\n\n" + signed + "\n",
			signed + "\n",
			false,
		},
		{
			"a last paragraph git does not read",
			"refactor!: drop it\n\nThe body.\n\nBREAKING CHANGE: it is gone, and\nwhat replaces it is" +
				" named\nover three lines.\n" + reason + "\n",
			"",
			false,
		},
	} {
		trailers, err := ParseTrailers(tc.parsed)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}

		if err := CheckTrailers(tc.message, trailers); (err == nil) != tc.ok {
			t.Errorf("%s: CheckTrailers = %v, want ok %v", tc.name, err, tc.ok)
		}
	}
}

// ParseTrailers reads what git interpret-trailers --parse prints, and refuses
// a line that is not a trailer.
func TestParseTrailers(t *testing.T) {
	got, err := ParseTrailers(signed + "\n" + link + "\n")
	if err != nil {
		t.Fatal(err)
	}

	want := []Trailer{
		{Key: "Signed-off-by", Value: "A Person <a.person@example.com>"},
		{Key: "Link", Value: "issue:#276"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("ParseTrailers = %v, want %v", got, want)
	}

	if got, err := ParseTrailers(""); err != nil || got != nil {
		t.Errorf("ParseTrailers(\"\") = %v, %v, want none", got, err)
	}

	if _, err := ParseTrailers("not a trailer\n"); err == nil {
		t.Error("ParseTrailers of a line that is not a trailer: want an error")
	}
}

// CheckDecisionReason admits trailers with a reason and a link, and refuses
// them without either, or with a link that holds a URL.
func TestCheckDecisionReason(t *testing.T) {
	for _, tc := range []struct {
		name     string
		trailers []string
		ok       bool
	}{
		{"both", []string{reason, link, signed}, true},
		{"neither", []string{signed}, false},
		{"no link", []string{reason, signed}, false},
		{"no reason", []string{link, signed}, false},
		{"a link holding a URL", []string{reason, urlLink}, false},
	} {
		trailers, err := ParseTrailers(strings.Join(tc.trailers, "\n"))
		if err != nil {
			t.Fatal(err)
		}

		if err := CheckDecisionReason(trailers); (err == nil) != tc.ok {
			t.Errorf("%s: CheckDecisionReason = %v, want ok %v", tc.name, err, tc.ok)
		}
	}
}
