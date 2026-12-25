// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package checkout_test

import (
	"io/fs"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/checkout"
)

// A tag's tree is that of the commit it names, whether the tag is an object of its own
// or not, and what a later commit holds is not in it.
func TestTag(t *testing.T) {
	const light, annotated = "v1.0.0", "sdk/v2.0.0"

	r := newRepository(t)

	for _, tag := range [][]string{{light}, {"-a", "-m", "a release", annotated}} {
		name := tag[len(tag)-1]

		r.write(0o600, map[string]string{file: name})
		r.write(0o700, map[string]string{script: "#!/bin/sh\n"})
		r.commit()
		r.git(append([]string{"tag", "--no-sign"}, tag...)...)
	}

	r.write(0o600, map[string]string{added: ""})
	r.commit()

	for _, tag := range []string{light, annotated} {
		source, err := checkout.Tag(t.Context(), r.dir, tag)
		if err != nil {
			t.Fatal(err)
		}

		if got := files(t, source); !slices.Equal(got, []string{file, script}) {
			t.Errorf("%s holds %q, want %s and %s", tag, got, file, script)
		}

		if got, err := fs.ReadFile(source, file); err != nil || string(got) != tag {
			t.Errorf("%s: %s holds %q, %v; want the tag's", tag, file, got, err)
		}
	}
}

// What names no tag of the repository gives no tree: a branch, a commit, a pattern, a
// refspec, or a tag it lacks.
func TestTagFails(t *testing.T) {
	const tag = "v1.0.0"

	r := newRepository(t)
	r.write(0o600, map[string]string{file: ""})
	commit := r.commit()
	r.git("tag", "--no-sign", tag)

	for _, name := range []string{"", "main", head, commit, "v*", tag + ":refs/heads/x", "v1.0.1"} {
		if source, err := checkout.Tag(t.Context(), r.dir, name); err == nil || source != nil {
			t.Errorf("Tag(%q) = %v, %v; want an error alone", name, source, err)
		}
	}

	if _, err := checkout.Tag(t.Context(), t.TempDir(), tag); err == nil {
		t.Error("Tag reads a directory that is no repository, want an error")
	}
}
