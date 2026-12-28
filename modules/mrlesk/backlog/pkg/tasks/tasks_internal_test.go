// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package tasks

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// folderConfig is the configuration in the directory backlog makes by default.
const folderConfig = "backlog/config.yml"

// repository returns a tree that holds files, the contents of each by its path.
func repository(files map[string]string) tree.Tree {
	fsys := fstest.MapFS{}
	for name, contents := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(contents)}
	}

	return tree.FS{FS: fsys}
}

// Read finds a project where backlog does, by its configuration, and reads its
// open and completed tasks by the prefix that configuration sets.
func TestRead(t *testing.T) {
	const (
		proj   = "project_name: \"p\"\ntask_prefix: \"proj\"\n"
		prefix = "PROJ"
		first  = "PROJ-1"
		// old is a configuration another takes precedence over.
		old = "task_prefix: old\n"
	)

	for name, tt := range map[string]struct {
		files  map[string]string
		prefix string
		ids    []string
		none   bool
	}{
		"no project": {
			files: map[string]string{"backlog/tasks/task-1 - A.md": "", "README.md": ""}, none: true,
		},
		"open and completed": {
			files: map[string]string{
				folderConfig:                            proj,
				"backlog/tasks/proj-12 - Fix - it.md":   "",
				"backlog/tasks/PROJ-12.1 - A part.md":   "",
				"backlog/tasks/notes.md":                "",
				"backlog/tasks/other-3 - Not its.md":    "",
				"backlog/completed/proj-2 - Done.md":    "",
				"backlog/archive/tasks/proj-9 - No.md":  "",
				"backlog/drafts/draft-1 - Not a one.md": "",
			},
			prefix: prefix, ids: []string{"PROJ-12", "PROJ-12.1", "PROJ-2"},
		},
		"no prefix set": {
			files: map[string]string{
				folderConfig: "project_name: p\n", "backlog/tasks/task-1 - A.md": "",
			},
			prefix: "TASK", ids: []string{"TASK-1"},
		},
		"a hidden directory": {
			files:  map[string]string{".backlog/config.yaml": proj, ".backlog/tasks/proj-1 - A.md": ""},
			prefix: prefix, ids: []string{first},
		},
		"a directory of the root's choice": {
			files: map[string]string{
				rootConfig: "projectName: p\nbacklogDirectory: docs/work/\n" +
					"task_prefix: proj\n",
				"docs/work/tasks/proj-1.md": "", folderConfig: old,
			},
			prefix: prefix, ids: []string{first},
		},
		"the root's configuration first": {
			files: map[string]string{
				rootConfig: proj, folderConfig: old,
				"backlog/tasks/proj-1 - A.md": "",
			},
			prefix: prefix, ids: []string{first},
		},
		"a root configuration that names no project": {
			files: map[string]string{
				rootConfig: old, folderConfig: proj,
			},
			prefix: prefix,
		},
		"a root configuration alone": {
			files:  map[string]string{rootConfig: proj, ".backlog/tasks/proj-1 - A.md": ""},
			prefix: prefix, ids: []string{first},
		},
	} {
		got, ok, err := Read(t.Context(), repository(tt.files))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if ok == tt.none || got.Prefix != tt.prefix || !slices.Equal(got.IDs, tt.ids) {
			t.Errorf("%s: Read = %+v, %v, want %s %v", name, got, ok, tt.prefix, tt.ids)
		}
	}
}

// A project whose configuration can't be followed is an error, never no project.
func TestRead_Refused(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"not YAML":              {folderConfig: "task_prefix: [\n"},
		"a prefix with a digit": {folderConfig: "task_prefix: p2\n"},
		"a directory outside": {
			rootConfig: "project_name: p\nbacklog_directory: ../work\n",
		},
		"no directory": {rootConfig: "project_name: p\n"},
	} {
		if got, ok, err := Read(t.Context(), repository(files)); err == nil {
			t.Errorf("%s: Read = %+v, %v, want an error", name, got, ok)
		}
	}
}
