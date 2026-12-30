// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package releases_test

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases"
)

// attestation returns an attestation, as GitHub lists it, of statement.
func attestation(statement string) string {
	return fmt.Sprintf(`{"bundle":{"dsseEnvelope":{"payload":%q}}}`,
		base64.StdEncoding.EncodeToString([]byte(statement)))
}

func TestStatements(t *testing.T) {
	const commit = "d4d1f8338893cd397c3be8c65085e83a7ecbafca"

	released := attestation(`{"predicateType":"` + releases.StatementType + `v0.2"}`)
	built := attestation(`{"predicateType":"https://slsa.dev/provenance/v1"}`)

	for name, tc := range map[string]struct {
		status  int
		body    string
		want    int
		wantErr string
	}{
		"one of two kinds": {
			status: http.StatusOK, body: `{"attestations":[` + built + `,` + released + `]}`, want: 1,
		},
		"none of the commit": {status: http.StatusNotFound},
		"refused":            {status: http.StatusForbidden, wantErr: "Forbidden"},
		"no bundle": {
			status: http.StatusOK, body: `{"attestations":[{"bundle":null}]}`, wantErr: "no bundle",
		},
		"no statement": {
			status: http.StatusOK, body: `{"attestations":[` + attestation("x") + `]}`,
			wantErr: "statement",
		},
	} {
		t.Run(name, func(t *testing.T) {
			rt := &roundTrip{status: tc.status, body: tc.body}

			got, err := releases.Statements(
				t.Context(), &http.Client{Transport: rt}, "o/x", commit, "t")
			if len(got) != tc.want || (err == nil) != (tc.wantErr == "") ||
				err != nil && !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Statements = %q, %v; want %d, saying %q", got, err, tc.want, tc.wantErr)
			}

			if rt.path != "/repos/o/x/attestations/sha1:"+commit || rt.auth != bearer {
				t.Errorf("read %s as %q", rt.path, rt.auth)
			}

			for _, bundle := range got {
				if !strings.Contains(released, bundle) {
					t.Errorf("Statements returns %s, which GitHub didn't list", bundle)
				}
			}
		})
	}
}
