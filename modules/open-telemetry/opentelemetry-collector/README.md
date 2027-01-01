<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# open-telemetry/opentelemetry-collector

[`config.yaml`](config.yaml) configures the collector to write the spans it
receives to a file, keeping of their attributes only how Dagger's engine cache
answered each operation, how much CPU time each process it ran used, and the
receipt a check leaves of how its tool's run ended. `cmd/traced` summarizes such
a file: where the commands that sent the spans spent their time, by the span
names that ran longest on their own, and how many operations the engine took
from its cache. A span that waits on another's work has no time of its own, and
a process's is at most the CPU time it used. It also lists what the checks noted
beside their results, such as that one compared nothing, which a check that
passes says nowhere else.

[`logs.yaml`](logs.yaml), read after it, has the collector also write what the
commands of a Dagger session printed, without the files and the calls that
Dagger sends as logs too. Dagger sends its logs only to the address that
`OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` gives, with the path `/v1/logs`.

<!-- BEGIN library -->

| Package                    | What it does                                                                                                                                                    | Plain Go |
| :------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/traced`](pkg/traced) | Summarizes where a job's commands spent their time, from the spans an OpenTelemetry collector's file exporter wrote: one JSON object of resource spans per line | yes      |

<details><summary>go get modules/open-telemetry/opentelemetry-collector</summary>

```bash
# COMMIT is the one that a release's notes name.
at=github.com/khrisrichardson/khres/modules
go get "$at/open-telemetry/opentelemetry-collector@$COMMIT"
```

</details>

<details><summary>pkg/traced</summary>

Package traced summarizes where a job's commands spent their time, from the
spans an OpenTelemetry collector's file exporter wrote: one JSON object of
resource spans per line. It also lists what the job's checks noted.

</details>

<!-- END library -->

```bash
cd modules/open-telemetry/opentelemetry-collector && go test ./...
```
