// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package version_test

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/version"
)

// SemVerExpr reads a version whose minor and patch may be left out, and
// FullSemVerExpr one that has all three, each with its components named.
func TestSemVerExprs(t *testing.T) {
	short, full := regexp.MustCompile(version.SemVerExpr), regexp.MustCompile(version.FullSemVerExpr)
	for name, want := range map[string][2]bool{
		v1:                  {true, false},
		"1.2":               {true, false},
		"v1.2.3":            {true, true},
		"1.2.3-rc.1+build5": {true, true},
		"01.2.3":            {false, false},
		"1.2.3.4":           {false, false},
		"release-1.2.3":     {false, false},
	} {
		assert.Equal(t, want[0], short.MatchString(name), "SemVerExpr on %s", name)
		assert.Equal(t, want[1], full.MatchString(name), "FullSemVerExpr on %s", name)
	}

	m := full.FindStringSubmatch("v1.2.3-rc.1+build5")
	for group, want := range map[string]string{
		"major": "1", "minor": "2", "patch": "3", "prerelease": "rc.1", "buildmetadata": "build5",
	} {
		assert.Equal(t, want, m[full.SubexpIndex(group)], group)
	}
}

// PrefixedSemVerExpr reads a version after a literal prefix only.
func TestPrefixedSemVerExpr(t *testing.T) {
	re := regexp.MustCompile(version.PrefixedSemVerExpr("a.b+c/"))
	assert.True(t, re.MatchString("a.b+c/v1.2.3"))
	assert.False(t, re.MatchString("axb+c/v1.2.3"), "the prefix is literal")
	assert.False(t, re.MatchString("v1.2.3"))
	assert.Equal(t, "2", re.FindStringSubmatch("a.b+c/1.2")[re.SubexpIndex("minor")])
}

// DefaultSemVer fills in an unset filter and policy, and keeps what is set.
func TestDefaultSemVer(t *testing.T) {
	f, p := version.DefaultSemVer(nil, nil, version.SemVerExpr)
	assert.Equal(t, version.SemVerExpr, f.RegExp.Expr)
	assert.Equal(t, "*", p.SemVer.Constraints)

	equals := &version.Filter{Equals: &version.Equals{Value: v1}}
	numerical := &version.Policy{Numerical: &version.Numerical{}}
	f, p = version.DefaultSemVer(equals, numerical, version.SemVerExpr)
	assert.Same(t, equals, f)
	assert.Nil(t, f.RegExp, "an exact match is kept")
	assert.Nil(t, p.SemVer, "a set strategy is kept")
	assert.Equal(t, version.OrderDesc, p.Numerical.Order, "the policy is defaulted")
}
