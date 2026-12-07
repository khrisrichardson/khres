module github.com/khrisrichardson/khres/toolchains/wolfi-dev/os/pkg

go 1.27.4

require github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg v0.0.0-00010101000000-000000000000

require (
	dagger.io/dagger v1.0.0-beta.31 // indirect
	github.com/99designs/gqlgen v0.17.94 // indirect
	github.com/Khan/genqlient v0.8.1 // indirect
	github.com/adrg/xdg v0.5.3 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/dagger/querybuilder v0.0.0-20260402040506-574a5e81cb59 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/toolchains/siderolabs/omni/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/toolchains/siderolabs/talos/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/toolchains/yaml/go-yaml/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/monochromegane/go-gitignore v0.0.0-20200626010858-205db1a8cc00 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/sosodev/duration v1.4.0 // indirect
	github.com/vektah/gqlparser/v2 v2.5.36 // indirect
	go.opentelemetry.io/auto/sdk v1.2.1 // indirect
	go.opentelemetry.io/otel v1.47.0 // indirect
	go.opentelemetry.io/otel/log v1.47.0 // indirect
	go.opentelemetry.io/otel/metric v1.47.0 // indirect
	go.opentelemetry.io/otel/trace v1.47.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg => ../../../dagger/dagger/pkg
	github.com/khrisrichardson/khres/toolchains/golang/go/pkg => ../../../golang/go/pkg
	github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg => ../../../kptdev/krm-functions-catalog/pkg
	github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize => ../../../kubernetes-sigs/kustomize
	github.com/khrisrichardson/khres/toolchains/siderolabs/omni/pkg => ../../../siderolabs/omni/pkg
	github.com/khrisrichardson/khres/toolchains/siderolabs/talos/pkg => ../../../siderolabs/talos/pkg
	github.com/khrisrichardson/khres/toolchains/yaml/go-yaml/pkg => ../../../yaml/go-yaml/pkg
)
