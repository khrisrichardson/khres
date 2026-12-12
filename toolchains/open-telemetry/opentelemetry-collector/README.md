# open-telemetry/opentelemetry-collector

[`config.yaml`](config.yaml) configures the collector to write the spans it
receives to a file, keeping of their attributes only how Dagger's engine cache
answered each operation and how much CPU time each process it ran used.
`cmd/traced` summarizes such a file: where the commands that sent the spans
spent their time, by the span names that ran longest on their own, and how many
operations the engine took from its cache. A span that waits on another's work
has no time of its own, and a process's is at most the CPU time it used.

<!-- BEGIN library -->

| Package                    | What it does                                                                                                                                                    | Plain Go |
| :------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------- |
| [`pkg/traced`](pkg/traced) | Summarizes where a job's commands spent their time, from the spans an OpenTelemetry collector's file exporter wrote: one JSON object of resource spans per line | yes      |

<!-- END library -->

```bash
cd toolchains/open-telemetry/opentelemetry-collector && go test ./...
```
