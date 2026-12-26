// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package traced

import (
	"strings"
	"testing"
)

// FuzzRead checks that a file of spans reads as one span an ID, in their order, or as an
// error, and that a summary of what reads gives no name a time below zero and no more
// names than it lists.
func FuzzRead(f *testing.F) {
	f.Add(`{"resourceSpans":[{"scopeSpans":[{"spans":[` +
		`{"spanId":"r","name":"dagger call x","startTimeUnixNano":"0","endTimeUnixNano":"50"},` +
		`{"spanId":"e","parentSpanId":"r","name":"exec.run","startTimeUnixNano":"20",` +
		`"endTimeUnixNano":"40","links":[{"attributes":[` +
		`{"key":"dagger.io/link.purpose","value":{"stringValue":"wait"}},` +
		`{"key":"wcprof.wait.start_unix_ns","value":{"stringValue":"21"}},` +
		`{"key":"wcprof.wait.end_unix_ns","value":{"stringValue":"30"}}]}],"attributes":[` +
		`{"key":"wcprof.usage.exec_cgroup.cpu_user_us","value":{"intValue":"3"}}]}]}]}]}`)
	// A span that is its own parent, two that are each other's, and one that ends before
	// it starts.
	f.Add(`{"resourceSpans":[{"scopeSpans":[{"spans":[` +
		`{"spanId":"a","parentSpanId":"a","startTimeUnixNano":"0","endTimeUnixNano":"5","attributes":[` +
		`{"key":"wcprof.usage.exec_cgroup.cpu_user_us","value":{"intValue":"3"}}]},` +
		`{"spanId":"b","parentSpanId":"c","startTimeUnixNano":"0","endTimeUnixNano":"5","attributes":[` +
		`{"key":"wcprof.usage.exec_cgroup.cpu_user_us","value":{"intValue":"3"}}]},` +
		`{"spanId":"c","parentSpanId":"b","startTimeUnixNano":"9","endTimeUnixNano":"5"}]}]}]}`)
	// One at the top that ends before it starts.
	f.Add(`{"resourceSpans":[{"scopeSpans":[{"spans":[` +
		`{"spanId":"r","startTimeUnixNano":"9","endTimeUnixNano":"5"}]}]}]}`)

	f.Fuzz(func(t *testing.T, file string) {
		spans, err := Read(strings.NewReader(file))
		if err != nil {
			return
		}

		for i := 1; i < len(spans); i++ {
			if spans[i-1].ID >= spans[i].ID {
				t.Errorf("Read = %+v, want one span an ID, in order", spans)
			}
		}

		got := Summarize("job", spans)
		if got.Seconds < 0 || len(got.Top) > names {
			t.Errorf("Summarize = %+v", got)
		}

		for _, n := range got.Top {
			if n.Seconds <= 0 || n.Count < 1 {
				t.Errorf("%q has %v seconds in %d spans", n.Name, n.Seconds, n.Count)
			}
		}
	})
}
