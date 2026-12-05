# khres

khres is the build of a Go and Kubernetes repository and of the Talos clusters
it describes, written as [Dagger](https://dagger.io) modules: small Go programs,
each of which runs one tool in a container built from pinned inputs. Why Dagger,
and at what cost, is
[decision 1](docs/decisions/0001-the-build-is-dagger-modules.md).

## License

[Apache 2.0](LICENSE), except
[`cosign-validate`'s `talos.go`](toolchains/sigstore/cosign/cmd/validate/talos.go),
which ports Talos's image verification and so stays under Talos's license,
[MPL-2.0](https://mozilla.org/MPL/2.0/).
