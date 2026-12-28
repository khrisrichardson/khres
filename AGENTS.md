<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# Agents

Rules for any agent working in this repository.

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
  zeroed by suppressing them. Checks hold `//nolint` comments and ShellCheck's
  directives to this; none reads the others.
