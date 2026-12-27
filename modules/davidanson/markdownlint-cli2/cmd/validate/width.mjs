// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Prints the printWidth the installed Prettier formats a file with, from
// whichever configuration governs the file, or Prettier's own default.
//
// Usage: node width.mjs <prettier's executable> <file>

import { realpathSync } from "node:fs";
import { createRequire } from "node:module";

const [bin, file] = process.argv.slice(2);

// The package installed beside the executable.
const prettier = createRequire(realpathSync(bin))("prettier");

try {
  // As the prettier command does, it reads an .editorconfig too.
  const config = await prettier.resolveConfig(file, { editorconfig: true });
  const { options } = await prettier.getSupportInfo();
  const { default: width } = options.find(({ name }) => name === "printWidth");

  console.log(String(config?.printWidth ?? width));
} catch (error) {
  const path = await prettier.resolveConfigFile(file).catch(() => null);

  console.error(`Prettier cannot read ${path ?? "its configuration"}: ${error}`);
  process.exitCode = 1;
}
