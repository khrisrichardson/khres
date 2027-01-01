// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package renovate

import (
	"slices"
	"strings"
	"testing"
)

// A run that says it ended badly in one way alone did not do what it was asked.
func TestCompleted(t *testing.T) {
	const (
		ended   = `{"msg":"Repository finished"`
		stopped = `{"msg":"Host error","err":{"message":"no answer"}}` + "\n"
	)

	for log, want := range map[string]string{
		ended + "}":                        "",
		ended + `,"result":"error"}`:       "it stopped with error, exit code 0",
		ended + `,"exitCode":2}`:           "it stopped with , exit code 2",
		stopped + ended + `,"exitCode":2}`: "exit code 2: no answer",
		stopped:                            "does not say that it finished",
	} {
		_, err := completed(log)

		switch {
		case want == "" && err != nil:
			t.Errorf("completed(%s) = %v", log, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("completed(%s) = %v; want it to say %q", log, err, want)
		}
	}
}

// A requirement may move to what its range allows when the policy states one, and to any
// version Go lists when it states none or any.
func TestAllowedModule(t *testing.T) {
	p := &Pin{
		Newer: []string{"v3.2.1", "v3.3.0", "v3.4.0"}, Within: []string{"v3.3.0"}, Version: "v3.2.0",
	}

	for allowed, want := range map[string]string{
		"":        `/^(?:v3\.2\.0|v3\.2\.1)$/`,
		"*":       `/^(?:v3\.2\.0|v3\.2\.1|v3\.3\.0|v3\.4\.0)$/`,
		"< 3.4.0": `/^(?:v3\.2\.0|v3\.3\.0)$/`,
	} {
		if got := allowedModule(p, allowed); got != want {
			t.Errorf("allowedModule with %q = %s; want %s", allowed, got, want)
		}
	}
}

// Of several tags of whole versions that name one commit, the first by name says its
// release, so that each run says the same.
func TestTagOf_Several(t *testing.T) {
	tags := map[string]string{
		"latest": commit, "v4.3.2": commit, tagged: commit, "v4.3.3": commit, "v4.3.0": later,
	}

	got := make([]string, 0, len(tags))
	for range cap(got) {
		got = append(got, TagOf(tags, commit))
	}

	if slices.ContainsFunc(got, func(tag string) bool { return tag != tagged }) {
		t.Errorf("tags = %q; want %s each time", got, tagged)
	}
}
