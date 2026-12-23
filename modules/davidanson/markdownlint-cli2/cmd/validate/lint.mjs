// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Runs the installed markdownlint-cli2 as its own executable does, but for its
// output: what it finds is printed as a SARIF log, and all else on stderr. A
// formatter can otherwise be named only in the configuration of the Markdown it
// checks, which is the workspace's to write.
//
// Usage: node lint.mjs <markdownlint-cli2's executable> [its arguments]

import { realpathSync } from "node:fs";
import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";

const [bin, ...argv] = process.argv.slice(2);

try {
  // Both packages are the ones installed beside the executable.
  const installed = createRequire(realpathSync(bin));
  const { main } = await import(
    pathToFileURL(installed.resolve("markdownlint-cli2"))
  );
  const sarif = installed("markdownlint-cli2-formatter-sarif");

  process.exitCode = await main({
    argv,
    logMessage: console.error,
    logError: console.error,
    optionsOverride: { outputFormatters: [[sarif, { name: "/dev/stdout" }]] },
  });
} catch (error) {
  console.error(error);
  process.exitCode = 2;
}
