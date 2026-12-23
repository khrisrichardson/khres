// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

// unset is SARIF's default for each number go-sarif always writes, which says
// that it is not stated.
const unset = -1

// runIndexes are the properties that point into a list of their run, such as
// its rules, by position.
var runIndexes = map[string]bool{
	"index": true, "invocationIndex": true, "parentIndex": true, "ruleIndex": true,
	"runGraphIndex": true,
}

// Results returns what the tool that wrote log, a SARIF 2.1.0 log of one run,
// found, for a receipt to state: an empty list when it found nothing. It fails
// for a log that does not read, holds another number of runs, or whose run has
// no list of results, which says that what the tool found is not known, never
// that it found nothing.
//
// Each result states what the log does and no more. go-sarif reads a number a
// log leaves out as 0, such as a region's byteOffset, which would name the
// start of the file; here it is unset. So is each index into a list of the
// tool's run, since the receipt holds no such list: a rule or a file is named
// by its ID or URI. A result with no level gets the one SARIF gives it.
func Results(log string) ([]*sarif.Result, error) {
	read, err := sarif.FromString(log)
	if err != nil {
		return nil, fmt.Errorf("read the SARIF log: %w", err)
	}

	// What the log itself holds, before go-sarif fills in what it leaves out.
	var stated struct {
		Runs []struct {
			Results []any `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal([]byte(log), &stated); err != nil {
		return nil, fmt.Errorf("read the SARIF log: %w", err)
	}

	if len(read.Runs) != 1 || read.Runs[0] == nil {
		return nil, fmt.Errorf("the SARIF log holds %d runs, not one", len(read.Runs))
	}

	if stated.Runs[0].Results == nil {
		return nil, errors.New("the SARIF log's run has no list of results")
	}

	results := read.Runs[0].Results
	for i, r := range results {
		if r == nil {
			return nil, fmt.Errorf("result %d of the SARIF log is null", i)
		}

		unsetNumbers(reflect.ValueOf(r), stated.Runs[0].Results[i])

		if r.Level == "" {
			r.Level = levelOf(r.Kind)
		}
	}

	return results, nil
}

// levelOf returns the level SARIF (§3.27.10) gives a result of kind that states
// none: a warning when it is a failure, as one of no kind is, or else none.
func levelOf(kind string) string {
	if kind == "" || kind == "fail" {
		return "warning"
	}

	return "none"
}

// unsetNumbers sets to unset each number in value, which go-sarif read from
// stated, that stated leaves out or that points into a list of the run, and that
// go-sarif writes whatever it is.
func unsetNumbers(value reflect.Value, stated any) {
	value = reflect.Indirect(value)

	if value.Kind() == reflect.Slice {
		items, _ := stated.([]any)
		for i := range min(value.Len(), len(items)) {
			unsetNumbers(value.Index(i), items[i])
		}
	}

	if value.Kind() != reflect.Struct {
		return
	}

	object, _ := stated.(map[string]any)

	for i := range value.NumField() {
		field := value.Field(i)
		name, options, _ := strings.Cut(value.Type().Field(i).Tag.Get("json"), ",")
		item, ok := object[name]

		switch {
		case ok && !runIndexes[name]:
			unsetNumbers(field, item)
		case strings.Contains(options, "omitempty"):
		case field.CanInt():
			field.SetInt(unset)
		case field.CanFloat():
			field.SetFloat(unset)
		}
	}
}
