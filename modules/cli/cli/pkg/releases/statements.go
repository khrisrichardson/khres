// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package releases

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// StatementType starts the type of the statement that GitHub signs of an immutable release,
// which names the release's tag, its commit and its files. A version follows it.
const StatementType = "https://in-toto.io/attestation/release/"

// errNoBundle is why a statement that GitHub lists can't be read.
var errNoBundle = errors.New("GitHub lists a statement and gives no bundle of it")

// Statements returns what GitHub signed about the releases of repo, owner/name, made from
// commit: a Sigstore bundle each, as JSON, that nothing here has verified. There is none for
// a commit that no immutable release was made from. token, when set, authenticates the
// reads, as Latest says.
func Statements(
	ctx context.Context, client *http.Client, repo, commit, token string,
) ([]string, error) {
	var bundles []string

	address := api + "/repos/" + repo + "/attestations/sha1:" + url.PathEscape(commit) +
		"?per_page=100"
	for address != "" {
		var page struct {
			Attestations []struct {
				Bundle json.RawMessage `json:"bundle"`
			} `json:"attestations"`
		}

		// GitHub answers a commit with none as it does one that isn't there.
		found, next, err := get(ctx, client, address, token, &page)
		if err != nil {
			return nil, err
		}

		if !found {
			break
		}

		for i := range page.Attestations {
			bundle := page.Attestations[i].Bundle

			of, err := typeOf(bundle)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", address, err)
			}

			if strings.HasPrefix(of, StatementType) {
				bundles = append(bundles, string(bundle))
			}
		}

		address = next
	}

	return bundles, nil
}

// typeOf returns the type of the predicate that bundle, a Sigstore bundle, signs.
func typeOf(bundle json.RawMessage) (string, error) {
	var signed struct {
		Envelope struct {
			// Payload is base64 in JSON, which a []byte is read from.
			Payload []byte `json:"payload"`
		} `json:"dsseEnvelope"`
	}
	if err := json.Unmarshal(bundle, &signed); err != nil {
		return "", fmt.Errorf("read a Sigstore bundle: %w", err)
	}

	if len(signed.Envelope.Payload) == 0 {
		return "", errNoBundle
	}

	var statement struct {
		Type string `json:"predicateType"`
	}
	if err := json.Unmarshal(signed.Envelope.Payload, &statement); err != nil {
		return "", fmt.Errorf("read an in-toto statement: %w", err)
	}

	return statement.Type, nil
}
