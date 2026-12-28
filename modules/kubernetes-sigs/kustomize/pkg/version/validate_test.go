// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package version_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

func TestPolicyDefault(t *testing.T) {
	p := &version.Policy{
		Alphabetical: &version.Alphabetical{}, Numerical: &version.Numerical{}, SemVer: &version.SemVer{},
	}
	p.Default()
	assert.Equal(t, version.OrderDesc, p.Alphabetical.Order)
	assert.Equal(t, version.OrderDesc, p.Numerical.Order)
	assert.Equal(t, "*", p.SemVer.Constraints)

	set := &version.Policy{
		Numerical: &version.Numerical{Order: version.OrderAsc},
		SemVer:    &version.SemVer{Constraints: "^1"},
	}
	set.Default()
	assert.Equal(t, version.OrderAsc, set.Numerical.Order, "a set order is kept")
	assert.Equal(t, "^1", set.SemVer.Constraints, "set constraints are kept")
}

func TestPolicyValidate(t *testing.T) {
	tests := map[string]struct {
		policy  version.Policy
		wantErr string
	}{
		"empty": {},
		"semver": {
			policy: version.Policy{SemVer: &version.SemVer{Constraints: "^1.2", Template: "{{.major}}"}},
		},
		"alphabetical": {
			policy: version.Policy{Alphabetical: &version.Alphabetical{Order: version.OrderAsc}},
		},
		"numerical unset": {policy: version.Policy{Numerical: &version.Numerical{}}},
		"two strategies": {
			policy:  version.Policy{SemVer: &version.SemVer{}, Numerical: &version.Numerical{}},
			wantErr: "only one of",
		},
		"bad order": {
			policy:  version.Policy{Alphabetical: &version.Alphabetical{Order: badOrder}},
			wantErr: "policy.alphabetical.order",
		},
		"bad numerical order": {
			policy:  version.Policy{Numerical: &version.Numerical{Order: badOrder}},
			wantErr: "policy.numerical.order",
		},
		"bad constraints": {
			policy:  version.Policy{SemVer: &version.SemVer{Constraints: ">>1"}},
			wantErr: "policy.semver.constraints",
		},
		"bad template": {
			policy:  version.Policy{SemVer: &version.SemVer{Constraints: "*", Template: "{{"}},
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
		filter  version.Filter
		wantErr string
	}{
		"empty":  {},
		"equals": {filter: version.Filter{Equals: &version.Equals{Value: v1}}},
		"regexp": {filter: version.Filter{RegExp: &version.RegExp{Expr: `^v\d+$`}}},
		"both": {
			filter:  version.Filter{Equals: &version.Equals{Value: v1}, RegExp: &version.RegExp{Expr: "v"}},
			wantErr: "only one of",
		},
		"empty equals": {
			filter: version.Filter{Equals: &version.Equals{}}, wantErr: "filter.equals.value",
		},
		"empty regexp": {
			filter: version.Filter{RegExp: &version.RegExp{}}, wantErr: "filter.regexp.expr",
		},
		"bad regexp": {
			filter: version.Filter{RegExp: &version.RegExp{Expr: "("}}, wantErr: "filter.regexp.expr",
		},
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
	var p *version.Policy
	assert.NotPanics(t, p.Default)
}

// ValidateSpec names the spec field of an invalid filter and policy, and takes an
// unset one as valid.
func TestValidateSpec(t *testing.T) {
	require.NoError(t, version.ValidateSpec(nil, nil))
	err := version.ValidateSpec(&version.Filter{RegExp: &version.RegExp{Expr: "("}},
		&version.Policy{SemVer: &version.SemVer{Constraints: ">>1"}})
	require.ErrorContains(t, err, "spec.filter.regexp.expr")
	require.ErrorContains(t, err, "spec.policy.semver.constraints")
	assert.ErrorContains(t, version.ValidateSpec(
		nil, &version.Policy{Alphabetical: &version.Alphabetical{Order: badOrder}},
	),
		"spec.policy.alphabetical.order")
}
