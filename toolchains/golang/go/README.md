# golang/go

<!-- BEGIN modules -->

| Module        | Path                           | What it is                                                                                                                                                                       |
| :------------ | :----------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `go-validate` | [`cmd/validate`](cmd/validate) | A Dagger module that checks the workspace's Go modules with the Go toolchain: their tests, with the race detector but for long ones, and a reason beside every replace directive |
| `golang`      | [`cmd/golang`](cmd/golang)     | A Dagger module for the Go toolchain, from pinned Wolfi packages on the wolfi module's build-base layer, with shared module and build caches and one method per go subcommand    |

<!-- END modules -->

The build-base layer is for the race detector's cgo. The toolchain module is
named `golang`, not `go`, because the Go SDK names the `dagger/go` dependency it
gives every module `go`, and the two would clash.

Its `build-version` reads the Go that built a binary, from the build information
Go embeds in it.

```bash
dagger call golang --source=. with-work-dir --path=path/to/module test \
	with-exec --args=./... stdout
```

## The CBOM library

[`pkg/cbom`](pkg/cbom) is a plain Go package that writes a cryptography bill of
materials of a Go executable: every algorithm and protocol it can run, as
CycloneDX 1.6 `cryptographic-asset` components, each linked to the Go module
that provides it. It reads the binary, as `govulncheck -mode binary` does,
because the linker keeps only the functions a program can reach. A table maps
the packages, types and generic instantiations of Go's `crypto` packages, and of
the other modules that implement cryptography, to what they implement. The
instantiations name their type arguments, so an ECDSA over P-256 is told from
one over P-384. A package of one of those modules that no rule classifies fails
the CBOM, and a test fails when a Go release adds one.

## The go list library

[`pkg/golist`](pkg/golist) reads what `go list -deps -json` prints: which
imports are a command's own, from its main module and any module a replace
points at a directory, and which come with its dependencies.

## Library

<!-- BEGIN library -->

| Package                    | What it does                                                                                                                                                                                                                 |
| :------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`pkg/cbom`](pkg/cbom)     | Writes a cryptography bill of materials (CBOM) of a Go executable: the cryptographic algorithms and protocols it can run, as CycloneDX 1.6 cryptographic-asset components, each provided by the Go module that implements it |
| [`pkg/golist`](pkg/golist) | Reads the output of go list -json: one JSON object per package, as the go command writes it                                                                                                                                  |

<!-- END library -->

## Running it

<!-- BEGIN running -->

| Command                                                                        | What it does                                               |
| :----------------------------------------------------------------------------- | :--------------------------------------------------------- |
| [`dagger call go-validate --help`](cmd/validate)                               | lists the functions of `go-validate`                       |
| [`dagger call golang --help`](cmd/golang)                                      | lists the functions of `golang`                            |
| [`dagger check go-validate/modules/test`](cmd/validate/main.go#L78)            | fails when a test fails in the Go module                   |
| [`dagger check go-validate/replaces`](cmd/validate/replaces.go#L29)            | fails when a replace directive in any go.mod has no reason |
| [`dagger generate --generator=golang/bindings -y`](cmd/golang/bindings.go#L39) | regenerates commands.gen.go from the pinned go             |

| Pin                                          | Pinned by               | Verified by                                    | Value       |
| :------------------------------------------- | :---------------------- | :--------------------------------------------- | :---------- |
| `https://packages.wolfi.dev/os?name=git`     | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `2.56.1-r4` |
| `https://packages.wolfi.dev/os?name=go-1.27` | `alpinelinux/apk-tools` | its repository's signing key, which apk checks | `1.27.5-r0` |

<!-- END running -->
