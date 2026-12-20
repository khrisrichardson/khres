// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package identity reads the identity Sigstore's Fulcio certifies for an OIDC
// token, which a keyless signature is verified by. It is plain Go.
package identity

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

// githubServer is what Fulcio puts before a GitHub Actions token's
// job_workflow_ref to name the workflow a certificate is issued to.
const githubServer = "https://github.com/"

// Workflow returns the identity and issuer Fulcio certifies for a GitHub
// Actions OIDC token: the workflow of its job_workflow_ref, on GitHub, and its
// iss. It is false for a token with no job_workflow_ref. The token is read,
// not verified: it is the caller's own, and only names what to look for.
func Workflow(token string) (identity, issuer string, ok bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", "", false
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", "", false
	}

	var claims struct {
		Issuer      string `json:"iss"`
		WorkflowRef string `json:"job_workflow_ref"`
	}
	if json.Unmarshal(payload, &claims) != nil || claims.Issuer == "" || claims.WorkflowRef == "" {
		return "", "", false
	}

	return githubServer + claims.WorkflowRef, claims.Issuer, true
}
