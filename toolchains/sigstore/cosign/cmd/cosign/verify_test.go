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
