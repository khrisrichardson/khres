// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package attestation reads what cosign verify-attestation prints: a DSSE
// envelope to a line, each holding an in-toto statement whose predicate is
// the attested document. It is plain Go.
package attestation

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// Predicates returns the predicate of each in-toto statement of out, the
// envelopes cosign verify-attestation writes, one JSON object to a line.
func Predicates(out string) ([]string, error) {
	preds := []string{}

	for line := range strings.Lines(out) {
		if strings.TrimSpace(line) == "" {
			continue
		}

		var envelope struct {
			Payload string `json:"payload"`
		}
		if err := json.Unmarshal([]byte(line), &envelope); err != nil {
			return nil, fmt.Errorf("read an attestation envelope: %w", err)
		}

		payload, err := base64.StdEncoding.DecodeString(envelope.Payload)
		if err != nil {
			return nil, fmt.Errorf("decode an attestation payload: %w", err)
		}

		var statement struct {
			Predicate json.RawMessage `json:"predicate"`
		}
		if err := json.Unmarshal(payload, &statement); err != nil {
			return nil, fmt.Errorf("read an in-toto statement: %w", err)
		}

		preds = append(preds, string(statement.Predicate))
	}

	return preds, nil
}
