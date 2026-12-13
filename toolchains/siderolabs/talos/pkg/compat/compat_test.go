// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package compat

import (
	"strings"
	"testing"
)

func TestKubernetesProgram(t *testing.T) {
	for tag, pkg := range map[string]string{
		"v1.14.7": "talos114", "v1.9.0": "talos19", "v1.15.0-beta.1": "talos115",
	} {
		program, err := KubernetesProgram(tag)
		if err != nil {
			t.Fatalf("KubernetesProgram(%s): %v", tag, err)
		}

		if !strings.Contains(program, "/compatibility/"+pkg+`"`) {
			t.Errorf("KubernetesProgram(%s) does not import %s:\n%s", tag, pkg, program)
		}
	}

	if _, err := KubernetesProgram("latest"); err == nil {
		t.Error("a tag that is not SemVer was accepted")
	}
}
