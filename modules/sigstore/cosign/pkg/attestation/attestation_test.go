// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package attestation_test

import (
	"encoding/base64"
	"testing"

	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/attestation"
)

func TestPredicates(t *testing.T) {
	statement := `{"_type":"https://in-toto.io/Statement/v1",` +
		`"predicateType":"https://openvex.dev/ns","predicate":{"statements":[]}}`
	envelope := `{"payloadType":"application/vnd.in-toto+json","payload":"` +
		base64.StdEncoding.EncodeToString([]byte(statement)) + `","signatures":[]}`

	got, err := attestation.Predicates(envelope + "\n\n" + envelope + "\n")
	if err != nil {
		t.Fatal(err)
	}

	if want := `{"statements":[]}`; len(got) != 2 || got[0] != want || got[1] != want {
		t.Errorf("Predicates = %q, want two of %q", got, want)
	}

	if got, err := attestation.Predicates(""); err != nil || len(got) != 0 {
		t.Errorf("Predicates of nothing = %q, %v; want none", got, err)
	}

	if _, err := attestation.Predicates("not json\n"); err == nil {
		t.Error("an unreadable envelope was not reported")
	}
}
