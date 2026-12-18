# Agents

Rules for any agent working in this repository.

- Never export a Directory a tool module returns over a working tree; take its
  changes only through a Changeset. A tool module's `Directory`, on the module
  and on each command, returns the whole source after the tool has run, so
  exporting it can remove or replace files the tool never touched. This rule
  goes when [#438](https://github.com/khrisrichardson/khres/issues/438) replaces
  `Directory` with a Changeset.
- Never make a check pass by deleting, emptying or narrowing what it reads; fix
  the cause, or record in the change why the check no longer applies. A check
  over nothing passes forever. This rule goes when
  [#127](https://github.com/khrisrichardson/khres/issues/127) and
  [#194](https://github.com/khrisrichardson/khres/issues/194) make a check that
  examined nothing fail on its own.
- Remove or rename a check, counter or ratchet in a change of its own, with its
  reason in the body, never in a change that would otherwise fail it. This rule
  goes when [#185](https://github.com/khrisrichardson/khres/issues/185) refuses
  a ratchet whose counter is gone.
- Write every suppression (`//nolint`, `#nosec`, `nosemgrep` or any other skip
  marker) with its rule and its reason on the same line, so findings can't be
  zeroed by suppressing them. This rule goes when
  [#207](https://github.com/khrisrichardson/khres/issues/207) checks every
  suppression syntax.
