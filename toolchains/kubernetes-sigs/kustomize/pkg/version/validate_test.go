// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package version

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPolicyDefault(t *testing.T) {
	p := &Policy{Alphabetical: &Alphabetical{}, Numerical: &Numerical{}, SemVer: &SemVer{}}
	p.Default()
	assert.Equal(t, OrderDesc, p.Alphabetical.Order)
	assert.Equal(t, OrderDesc, p.Numerical.Order)
	assert.Equal(t, "*", p.SemVer.Constraints)

	set := &Policy{Numerical: &Numerical{Order: OrderAsc}, SemVer: &SemVer{Constraints: "^1"}}
	set.Default()
	assert.Equal(t, OrderAsc, set.Numerical.Order, "a set order is kept")
	assert.Equal(t, "^1", set.SemVer.Constraints, "set constraints are kept")
}

func TestPolicyValidate(t *testing.T) {
	tests := map[string]struct {
		policy  Policy
		wantErr string
	}{
		"empty":           {},
		"semver":          {policy: Policy{SemVer: &SemVer{Constraints: "^1.2", Template: "{{.major}}"}}},
		"alphabetical":    {policy: Policy{Alphabetical: &Alphabetical{Order: OrderAsc}}},
		"numerical unset": {policy: Policy{Numerical: &Numerical{}}},
		"two strategies": {
			policy:  Policy{SemVer: &SemVer{}, Numerical: &Numerical{}},
			wantErr: "only one of",
		},
		"bad order": {
			policy:  Policy{Alphabetical: &Alphabetical{Order: badOrder}},
			wantErr: "policy.alphabetical.order",
		},
		"bad numerical order": {
			policy:  Policy{Numerical: &Numerical{Order: badOrder}},
			wantErr: "policy.numerical.order",
		},
		"bad constraints": {
			policy:  Policy{SemVer: &SemVer{Constraints: ">>1"}},
			wantErr: "policy.semver.constraints",
		},
		"bad template": {
			policy:  Policy{SemVer: &SemVer{Constraints: "*", Template: "{{"}},
			wantErr: "policy.semver.template",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := tt.policy.Validate()
			if tt.wantErr == "" {
				assert.NoError(t, err)

				return
			}

			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestFilterValidate(t *testing.T) {
	tests := map[string]struct {
		filter  Filter
		wantErr string
	}{
		"empty":  {},
		"equals": {filter: Filter{Equals: &Equals{Value: v1}}},
		"regexp": {filter: Filter{RegExp: &RegExp{Expr: `^v\d+$`}}},
		"both": {
			filter:  Filter{Equals: &Equals{Value: v1}, RegExp: &RegExp{Expr: "v"}},
			wantErr: "only one of",
		},
		"empty equals": {filter: Filter{Equals: &Equals{}}, wantErr: "filter.equals.value"},
		"empty regexp": {filter: Filter{RegExp: &RegExp{}}, wantErr: "filter.regexp.expr"},
		"bad regexp":   {filter: Filter{RegExp: &RegExp{Expr: "("}}, wantErr: "filter.regexp.expr"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := tt.filter.Validate()
			if tt.wantErr == "" {
				assert.NoError(t, err)

				return
			}

			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

// A nil policy, one left unset, has no defaults to fill.
func TestPolicyDefault_Nil(t *testing.T) {
	var p *Policy
	assert.NotPanics(t, p.Default)
}

// ValidateSpec names the spec field of an invalid filter and policy, and takes an
// unset one as valid.
func TestValidateSpec(t *testing.T) {
	require.NoError(t, ValidateSpec(nil, nil))
	err := ValidateSpec(&Filter{RegExp: &RegExp{Expr: "("}},
		&Policy{SemVer: &SemVer{Constraints: ">>1"}})
	require.ErrorContains(t, err, "spec.filter.regexp.expr")
	require.ErrorContains(t, err, "spec.policy.semver.constraints")
	assert.ErrorContains(t, ValidateSpec(nil, &Policy{Alphabetical: &Alphabetical{Order: badOrder}}),
		"spec.policy.alphabetical.order")
}
