// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package vex

import (
	"encoding/json"
	"fmt"
	"slices"

	openvex "github.com/openvex/go-vex/pkg/vex"
)

// Restates reports whether the newest of attested, OpenVEX documents as an
// image's attestations hold them, states what fresh, the document as it would
// be attested now, does: the same statements, whenever and in whichever
// document each was made. So a publisher attests an image's VEX again only
// when what it states changes, as when a newly known vulnerability reaches
// the binary, and not because the time did. With nothing attested, it
// restates nothing.
func Restates(attested []string, fresh []byte) (bool, error) {
	now, err := openvex.Parse(fresh)
	if err != nil {
		return false, fmt.Errorf("parse the fresh OpenVEX: %w", err)
	}

	var newest *openvex.VEX

	for _, a := range attested {
		v, perr := openvex.Parse([]byte(a))
		if perr != nil {
			return false, fmt.Errorf("parse an attested OpenVEX: %w", perr)
		}

		if newest == nil || issuedAfter(v, newest) {
			newest = v
		}
	}

	if newest == nil {
		return false, nil
	}

	was, err := stated(newest)
	if err != nil {
		return false, err
	}

	is, err := stated(now)
	if err != nil {
		return false, err
	}

	return slices.Equal(was, is), nil
}

// issuedAfter reports whether a was issued after b, a document with no time
// counting as the oldest.
func issuedAfter(a, b *openvex.VEX) bool {
	switch {
	case a.Timestamp == nil:
		return false
	case b.Timestamp == nil:
		return true
	}

	return a.Timestamp.After(*b.Timestamp)
}

// stated returns each statement of v as JSON, sorted, without the fields that
// name when or as what it was made: its @id and its times.
func stated(v *openvex.VEX) ([]string, error) {
	out := make([]string, 0, len(v.Statements))
	for i := range v.Statements {
		st := v.Statements[i]
		st.ID = ""
		st.Timestamp, st.LastUpdated, st.ActionStatementTimestamp = nil, nil, nil

		b, err := json.Marshal(st)
		if err != nil {
			return nil, fmt.Errorf("encode a statement: %w", err)
		}

		out = append(out, string(b))
	}

	slices.Sort(out)

	return out, nil
}
