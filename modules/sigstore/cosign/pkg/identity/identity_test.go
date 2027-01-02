// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package identity_test

import (
	"encoding/base64"
	"testing"

	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/identity"
)

func TestWorkflow(t *testing.T) {
	jwt := func(payload string) string {
		return "e30." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".sig"
	}

	subject, issuer, ok := identity.Workflow(jwt(`{
		"iss": "https://token.actions.githubusercontent.com",
		"job_workflow_ref": "o/r/.github/workflows/publish.yaml@refs/heads/main"}`))
	if !ok || subject != "https://github.com/o/r/.github/workflows/publish.yaml@refs/heads/main" ||
		issuer != "https://token.actions.githubusercontent.com" {
		t.Errorf("Workflow = %q, %q, %v", subject, issuer, ok)
	}

	for _, token := range []string{
		jwt(`{"iss": "https://accounts.google.com", "sub": "1"}`),
		jwt(`{"job_workflow_ref": "o/r/.github/workflows/publish.yaml@refs/heads/main"}`),
		jwt(`not json`),
		"not a token",
	} {
		if _, _, ok := identity.Workflow(token); ok {
			t.Errorf("Workflow(%q) is ok", token)
		}
	}
}
