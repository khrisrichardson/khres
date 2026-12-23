// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// closedSchema refuses the properties an object does not name, keeps what an
// object says of others, and drops the null of an optional value.
func TestClosedSchema(t *testing.T) {
	for _, test := range []struct{ name, in, want string }{
		{
			"an object that names its properties is closed",
			`{"definitions":{"A":{"properties":{"b":{"type":"string"}}}}}`,
			`{"definitions":{"A":{"additionalProperties":false,"properties":{"b":{"type":"string"}}}}}`,
		},
		{
			"what an object says of others stays",
			`{"additionalProperties":{"type":"string"},"properties":{}}`,
			`{"additionalProperties":{"type":"string"},"properties":{}}`,
		},
		{
			"an object that names none stays open",
			`{"type":"object"}`,
			`{"type":"object"}`,
		},
		{
			"an optional value is what it holds, on either side",
			`[{"anyOf":[{"$ref":"#/a"},{"type":"null"}],"description":"d"},` +
				`{"anyOf":[{"type":"null"},{"properties":{}}]}]`,
			`[{"$ref":"#/a"},{"additionalProperties":false,"properties":{}}]`,
		},
		{
			"another choice stays",
			`{"anyOf":[{"type":"string"},{"type":"integer"}]}`,
			`{"anyOf":[{"type":"string"},{"type":"integer"}]}`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := closedSchema([]byte(test.in))
			if err != nil {
				t.Fatal(err)
			}

			if string(got) != test.want {
				t.Errorf("got %s, want %s", got, test.want)
			}
		})
	}

	if _, err := closedSchema([]byte("no JSON")); err == nil {
		t.Error("a schema that is not JSON was closed")
	}
}
