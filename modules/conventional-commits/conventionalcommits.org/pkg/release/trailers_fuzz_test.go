// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// trailerKey is what ParseTrailers reads as a key.
var trailerKey = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// parsedSeeds are what git interpret-trailers --parse prints for the messages
// the tests check.
var parsedSeeds = []string{
	signed + "\n" + coAuthored + "\n",
	botSignOff + "\n",
	reason + "\n" + link + "\n" + signed + "\n",
	refs + "\n" + signed + "\n",
	"Closes: #7\n" + signed + "\n",
	"Closes: issue:#7\n" + signed + "\n",
	"signed-off-by: A Person <a.person@example.com>\n",
	"Reviewed-by: A Person <a.person@example.com>\n" + signed + "\n",
	"Signed-off-by: someone\n",
	reason + "\n" + urlLink + "\n" + signed + "\n",
	"Link: a\nLink: a b\n",
	"",
	"not a trailer\n",
}

// FuzzParseTrailers checks that ParseTrailers returns no trailers with an
// error, and that the trailers it reads, printed again as git prints them,
// read as the same trailers.
func FuzzParseTrailers(f *testing.F) {
	for _, parsed := range parsedSeeds {
		f.Add(parsed)
	}

	f.Fuzz(func(t *testing.T, parsed string) {
		trailers, err := ParseTrailers(parsed)
		if err != nil {
			if trailers != nil {
				t.Errorf("ParseTrailers(%q) = %v with %v", parsed, trailers, err)
			}

			return
		}

		var b strings.Builder

		for _, tr := range trailers {
			if !trailerKey.MatchString(tr.Key) || tr.Value != strings.TrimSpace(tr.Value) ||
				strings.Contains(tr.Value, "\n") {
				t.Fatalf("ParseTrailers(%q) read %q", parsed, tr)
			}

			b.WriteString(tr.Key + ": " + tr.Value + "\n")
		}

		again, err := ParseTrailers(b.String())
		if err != nil || !slices.Equal(again, trailers) {
			t.Errorf("ParseTrailers(%q) = %v, printed again reads %v, %v", parsed, trailers, again, err)
		}
	})
}

// FuzzCheckTrailers checks that CheckTrailers never says git leaves unread a
// trailer it read: for a message whose last paragraph is exactly the trailers
// git printed, and whose body holds no line shaped as a trailer, every line
// shaped as one is one git read.
func FuzzCheckTrailers(f *testing.F) {
	// testdata/fuzz keeps two claims, the first's value starting with the
	// second's, which it once said git left unread.
	for _, parsed := range parsedSeeds {
		f.Add("The body.", parsed)
	}

	f.Fuzz(func(t *testing.T, body, parsed string) {
		trailers, err := ParseTrailers(parsed)
		if err != nil || len(trailers) == 0 {
			return
		}

		for line := range strings.SplitSeq(body, "\n") {
			if trailerShaped.MatchString(line) {
				return
			}
		}

		lines := make([]string, 0, len(trailers))
		for _, tr := range trailers {
			lines = append(lines, tr.Key+": "+tr.Value)
		}

		message := "fix: mend it\n\n" + body + "\n\n" + strings.Join(lines, "\n") + "\n"

		if errs := unread(message, trailers); len(errs) != 0 {
			t.Errorf("CheckTrailers(%q, %v) says git leaves unread: %v", message, trailers, errs)
		}
	})
}
