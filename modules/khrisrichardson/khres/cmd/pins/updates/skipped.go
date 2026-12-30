// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package updates

import (
	"context"
	"fmt"
	"time"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// IsPrivate is why a private module is not looked up, nor moved by a lookup's report.
const IsPrivate = "it is private, by GOPRIVATE of " + File +
	", so no public host is asked about it and something else moves it"

// Skips returns why p leaves pin to something else that moves it, or nothing when it does
// not. No registry is to be asked about such a pin.
func Skips(p *policy.Policy, pin *marker.Pin) string {
	if why := p.For(pin).Disabled; why != "" {
		return leftBy(why)
	}

	if p.PrivatePackage(pin.Purl) {
		return IsPrivate
	}

	return ""
}

// leftBy returns that the rule with that description leaves a pin to something else.
func leftBy(description string) string {
	return fmt.Sprintf("%s leaves it to something else, by enabled: false: %s", File, description)
}

// Skipped returns what says of a pin what Skips does by source's update policy at now, as
// pkg/pins/apply asks it. A rule that says so is about a pin with a Transformer of its own
// too, and one written from a file, as Approval's is.
func Skipped(
	ctx context.Context, source tree.Tree, now time.Time,
) (func(pin *marker.Pin) (why string), error) {
	p, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, err
	}

	p = p.On(now)

	return func(pin *marker.Pin) string { return Skips(p, pin) }, nil
}
