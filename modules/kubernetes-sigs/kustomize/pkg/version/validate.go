// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package version

import (
	"errors"
	"fmt"
	"regexp"
	"text/template"

	"github.com/Masterminds/semver/v3"
)

// Default fills the unset fields of p: the DESC order of an alphabetical or numerical policy
// and the "*" constraints of a SemVer policy. A nil p, a policy left unset, has none.
func (p *Policy) Default() {
	if p == nil {
		return
	}

	if p.Alphabetical != nil && p.Alphabetical.Order == "" {
		p.Alphabetical.Order = OrderDesc
	}

	if p.Numerical != nil && p.Numerical.Order == "" {
		p.Numerical.Order = OrderDesc
	}

	if p.SemVer != nil && p.SemVer.Constraints == "" {
		p.SemVer.Constraints = "*"
	}
}

// Validate reports a policy with more than one strategy, an unknown order, or SemVer
// constraints or a template that do not parse.
func (p *Policy) Validate() error {
	if count(p.Alphabetical != nil, p.Numerical != nil, p.SemVer != nil) > 1 {
		return errors.New("policy: only one of alphabetical, numerical and semver can be set")
	}

	switch {
	case p.Alphabetical != nil:
		return validateOrder("policy.alphabetical", p.Alphabetical.Order)
	case p.Numerical != nil:
		return validateOrder("policy.numerical", p.Numerical.Order)
	case p.SemVer != nil:
		if _, err := semver.NewConstraint(p.SemVer.Constraints); err != nil {
			return fmt.Errorf("policy.semver.constraints: %w", err)
		}

		if _, err := template.New("semver").Parse(p.SemVer.Template); err != nil {
			return fmt.Errorf("policy.semver.template: %w", err)
		}
	}

	return nil
}

// Validate reports a filter with both an exact match and a regular expression, an empty one,
// or an expression that does not compile.
func (f *Filter) Validate() error {
	if f.Equals != nil && f.RegExp != nil {
		return errors.New("filter: only one of equals and regexp can be set")
	}

	if f.Equals != nil && f.Equals.Value == "" {
		return errors.New("filter.equals.value: must not be empty")
	}

	if f.RegExp != nil {
		if f.RegExp.Expr == "" {
			return errors.New("filter.regexp.expr: must not be empty")
		}

		if _, err := regexp.Compile(f.RegExp.Expr); err != nil {
			return fmt.Errorf("filter.regexp.expr: %w", err)
		}
	}

	return nil
}

// ValidateSpec reports an invalid filter or policy of a resource's spec, each error
// led by "spec.", the field it is in. Either may be nil, which is valid: it is
// unset.
func ValidateSpec(f *Filter, p *Policy) error {
	var errs []error

	if f != nil {
		if err := f.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("spec.%w", err))
		}
	}

	if p != nil {
		if err := p.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("spec.%w", err))
		}
	}

	return errors.Join(errs...)
}

// validateOrder reports an order other than ASC, DESC or unset.
func validateOrder(field, order string) error {
	switch order {
	case "", OrderAsc, OrderDesc:
		return nil
	}

	return fmt.Errorf("%s.order: %q is not ASC or DESC", field, order)
}

// count returns how many of conds are true.
func count(conds ...bool) int {
	n := 0

	for _, c := range conds {
		if c {
			n++
		}
	}

	return n
}
