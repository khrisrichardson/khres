<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# MrLesk/Backlog.md

[Backlog.md](https://github.com/MrLesk/Backlog.md) keeps a project's tasks as
Markdown files in its repository. This directory leaves out the `.md` of the
project's name: with it, every pattern for Markdown files, such as `**/*.md`,
would match the directory and each file in it.

<!-- BEGIN library -->

| Package                  | What it does                                                                                                                                                 | Plain Go |
| :----------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/tasks`](pkg/tasks) | Reads which tasks a repository keeps with Backlog.md, which holds each as a Markdown file named by its ID, such as "backlog/tasks/proj-12 - Fix the door.md" | yes      |

<details><summary>go get modules/mrlesk/backlog/pkg</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/mrlesk/backlog/pkg@$COMMIT" \
	"$at/khrisrichardson/khres/engine@$COMMIT"
```

</details>

<details><summary>pkg/tasks</summary>

Package tasks reads which tasks a repository keeps with Backlog.md, which holds
each as a Markdown file named by its ID, such as "backlog/tasks/proj-12 - Fix
the door.md". It finds the project's configuration and directory where the
backlog command does, reads the task prefix from that configuration, and runs
nothing.

</details>

<!-- END library -->

```bash
cd modules/mrlesk/backlog/pkg && go test ./...
```
