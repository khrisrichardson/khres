// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package moves

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// Pins returns source with its pins moved, and a record of each source whose pins
// moved or held. It looks the pins up, and moves those the lookup's report offers a
// version, each confirmed again at its source. One that a signature rule rejects, that
// is too young, or that its publisher withdrew is held, and the others move.
//
// It moves none when a pin could not be looked up or judged, or when a source does not
// have what the report says, and its error then says why of each.
func Pins[T tree.Tree](
	ctx context.Context, host Host[T], source T,
) (pinned T, records []Record, err error) {
	var none T

	found, err := Lookup(ctx, host, source)
	if err != nil {
		return none, nil, err
	}

	if unread := found.Unread(); len(unread) > 0 {
		return none, nil, errors.New(strings.Join(unread, "\n"))
	}

	report, err := pinsreport.Write(found.Found, nil)
	if err != nil {
		return none, nil, err
	}

	applied, err := host.Applied(ctx, source, report)
	if err != nil {
		return none, nil, err
	}

	stay, err := staying(applied)
	if err != nil {
		return none, nil, err
	}

	edits := make(tree.Edits, 0, len(applied.Written))
	for _, file := range slices.Sorted(maps.Keys(applied.Written)) {
		edits = append(edits, tree.Write(file, applied.Written[file]))
	}

	pinned, err = edited(ctx, host, source, edits)
	if err != nil {
		return none, nil, err
	}

	return pinned, found.recordsWithout(stay), nil
}

// staying returns the pins that stay because their publisher withdrew the version
// offered, or because it is too new or waits for approval or for its group, none of which
// says anything against the report.
// It fails when any other was refused, or could not be judged.
func staying(applied *pinsapply.Result) ([]pinsapply.Refusal, error) {
	if err := applied.Err(); err != nil {
		return nil, err
	}

	var (
		stay  []pinsapply.Refusal
		wrong []string
	)

	// The lookup has a record already of what its report holds back.
	for _, h := range applied.Held {
		switch h.Rule {
		case pinsapply.RuleTooNew, pinsapply.RuleApproval, pinsapply.RuleGroup:
			stay = append(stay, h)
		}
	}

	for _, r := range applied.Refused {
		if r.Rule == pinsapply.RuleWithdrawn || r.Rule == pinsapply.RuleApart {
			stay = append(stay, r)
		} else {
			wrong = append(wrong, fmt.Sprintf("%s: %s: %s", r.File, r.Rule, r.Message))
		}
	}

	if len(wrong) > 0 {
		return nil, fmt.Errorf("no pin moved, since a source does not have what the lookup found "+
			"there: run it again, in case the source changed in between:\n%s",
			strings.Join(wrong, "\n"))
	}

	return stay, nil
}

// recordsWithout returns l's records, with the sources of stay, pins that did not move
// after all, recorded as held.
func (l *LookedUp) recordsWithout(stay []pinsapply.Refusal) []Record {
	records := slices.Clone(l.records)

	for i := range l.pins {
		pin := &l.pins[i]

		at := slices.IndexFunc(stay, func(r pinsapply.Refusal) bool {
			return r.File == pin.File && r.Line == pin.Line
		})
		if at < 0 {
			continue
		}

		// Lookup looked it up by that setter, so it has one.
		setter, _ := pin.LookupSetter()

		for k := range records {
			if !samePin(records[k].Source, setter) {
				continue
			}

			records[k].Reason, records[k].Detail = reasonHeldWithdrawn, stay[at].Message

			switch stay[at].Rule {
			case pinsapply.RuleTooNew:
				records[k].Reason, records[k].To = reasonHeldFloor, ""
			case pinsapply.RuleApproval:
				records[k].Reason = reasonHeldApproval
			case pinsapply.RuleGroup, pinsapply.RuleApart:
				records[k].Reason = reasonHeldGroup
			}
		}
	}

	return records
}
