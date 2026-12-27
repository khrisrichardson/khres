// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// TestLicensesOf checks that a license is named from the notice that a file is under it,
// and that a text that gives notice of none names none.
func TestLicensesOf(t *testing.T) {
	const apacheNotice = `Copyright 2021 The Authors

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
`

	for name, tt := range map[string]struct {
		text string
		want []string
	}{
		"a notice":     {apacheNotice, []string{"Apache-2.0"}},
		"a copyright":  {"Copyright 2021 The Authors. All rights reserved.\n", nil},
		"no text":      {"", nil},
		"another text": {"Ask the authors before you use this.\n", nil},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := licensesOf(tt.text)
			if err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(got, tt.want) {
				t.Errorf("licenses = %q, want %q", got, tt.want)
			}
		})
	}
}
