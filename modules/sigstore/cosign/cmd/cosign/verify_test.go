// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/base64"
	"testing"
)

func TestWorkflowIdentity(t *testing.T) {
	jwt := func(payload string) string {
		return "e30." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".sig"
	}

	identity, issuer, ok := workflowIdentity(jwt(`{
		"iss": "https://token.actions.githubusercontent.com",
		"job_workflow_ref": "o/r/.github/workflows/publish.yaml@refs/heads/main"}`))
	if !ok || identity != "https://github.com/o/r/.github/workflows/publish.yaml@refs/heads/main" ||
		issuer != "https://token.actions.githubusercontent.com" {
		t.Errorf("workflowIdentity = %q, %q, %v", identity, issuer, ok)
	}

	for _, token := range []string{
		jwt(`{"iss": "https://accounts.google.com", "sub": "1"}`),
		jwt(`not json`),
		"not a token",
	} {
		if _, _, ok := workflowIdentity(token); ok {
			t.Errorf("workflowIdentity(%q) is ok", token)
		}
	}
}

func TestPredicates(t *testing.T) {
	statement := `{"_type":"https://in-toto.io/Statement/v1",` +
		`"predicateType":"https://openvex.dev/ns","predicate":{"statements":[]}}`
	envelope := `{"payloadType":"application/vnd.in-toto+json","payload":"` +
		base64.StdEncoding.EncodeToString([]byte(statement)) + `","signatures":[]}`

	got, err := predicates(envelope + "\n\n" + envelope + "\n")
	if err != nil {
		t.Fatal(err)
	}

	if want := `{"statements":[]}`; len(got) != 2 || got[0] != want || got[1] != want {
		t.Errorf("predicates = %q, want two of %q", got, want)
	}

	if got, err := predicates(""); err != nil || len(got) != 0 {
		t.Errorf("predicates of nothing = %q, %v; want none", got, err)
	}

	if _, err := predicates("not json\n"); err == nil {
		t.Error("an unreadable envelope was not reported")
	}
}
