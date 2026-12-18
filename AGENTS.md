# Agents

Rules for any agent working in this repository.

- Never export a Directory a tool module returns over a working tree; take its
  changes only through a Changeset. A tool module's `Directory`, on the module
  and on each command, returns the whole source after the tool has run, so
  exporting it can remove or replace files the tool never touched. This rule
  goes when [#438](https://github.com/khrisrichardson/khres/issues/438) replaces
  `Directory` with a Changeset.
