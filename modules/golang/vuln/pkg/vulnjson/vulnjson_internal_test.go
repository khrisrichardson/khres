// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package vulnjson

import (
	"strings"
	"testing"
)

// Findings reads each finding of a stream and skips every other message.
func TestFindings(t *testing.T) {
	stream := `{"config":{"protocol_version":"v1.0.0"}}
{"osv":{"id":"GO-1"}}
{"finding":{"osv":"GO-1","fixed_version":"v0.38.0",` +
		`"trace":[{"module":"golang.org/x/net","function":"Get"},{"module":"example.com/m"}]}}
{"finding":{"osv":"GO-2","trace":[{"module":"example.com/a"}]}}
`

	got, err := Findings(strings.NewReader(stream))
	if err != nil || len(got) != 2 {
		t.Fatalf("Findings = %+v, %v; want two findings", got, err)
	}

	if f := got[0]; f.OSV != "GO-1" || f.FixedVersion != "v0.38.0" || len(f.Trace) != 2 ||
		f.Trace[0].Module != "golang.org/x/net" || !f.Reached() {
		t.Errorf("first finding = %+v", f)
	}

	if f := got[1]; f.OSV != "GO-2" || f.Reached() || f.Tagged() {
		t.Errorf("second finding = %+v: want one that is neither reached nor fixed", f)
	}

	if _, err := Findings(strings.NewReader("{not json")); err == nil {
		t.Error("Findings read a stream that is not JSON")
	}
}

// A scan that found nothing is told from one that never ran.
func TestFindingsUnscanned(t *testing.T) {
	got, err := Findings(strings.NewReader(`{"config":{"protocol_version":"v1.0.0"}}`))
	if err != nil || len(got) != 0 {
		t.Errorf("Findings of a scan that found nothing = %+v, %v", got, err)
	}

	for _, unscanned := range []string{"", `{"osv":{"id":"GO-1"}}`} {
		if _, err := Findings(strings.NewReader(unscanned)); err == nil {
			t.Errorf("Findings took %q for a scan", unscanned)
		}
	}
}

// A stream of a protocol this package does not know is refused by its version,
// since what it finds in one may not be all there is.
func TestFindingsUnknownProtocol(t *testing.T) {
	for config, version := range map[string]string{
		`{"config":{"protocol_version":"v2.0.0"}}`: `"v2.0.0"`,
		`{"config":{}}`: `""`,
	} {
		_, err := Findings(strings.NewReader(config))
		if err == nil || !strings.Contains(err.Error(), version) ||
			!strings.Contains(err.Error(), protocolVersion) {
			t.Errorf("Findings of %s = %v; want an error naming %s and %s",
				config, err, version, protocolVersion)
		}
	}
}

// A fix is tagged when its version is a release, not a pseudo-version.
func TestTagged(t *testing.T) {
	for version, want := range map[string]bool{
		"v1.2.3":                               true,
		"v2.0.0+incompatible":                  true,
		"":                                     false,
		"v0.0.0-20240101120000-abcdefabcdef":   false,
		"v1.2.4-0.20240101120000-abcdefabcdef": false,
		"v2.0.0-20240101120000-abcdefabcdef+incompatible": false,
	} {
		f := Finding{FixedVersion: version}
		if got := f.Tagged(); got != want {
			t.Errorf("Tagged(%q) = %v, want %v", version, got, want)
		}
	}
}
