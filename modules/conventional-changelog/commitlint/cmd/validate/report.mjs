// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// A formatter for commitlint's --format that prints the report it is given as
// JSON: https://commitlint.js.org/reference/cli.html
export default (report) => JSON.stringify(report);
