module dagger/reconcile

go 1.27.5

require (
	dagger.io/dagger v1.0.0-beta.33
	github.com/Khan/genqlient v0.8.1
	github.com/dagger/otel-go v1.47.1-0.20261124213443-e79f0e10530f
	github.com/dagger/querybuilder v0.0.0-20260402040506-574a5e81cb59
	github.com/khrisrichardson/khres/modules/dagger/dagger/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/golang/go/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/mvdan/sh/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/siderolabs/omni/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg v0.0.0-20261218124150-9e7e74c47495
	github.com/vektah/gqlparser/v2 v2.5.66
	go.opentelemetry.io/otel v1.48.0
	go.opentelemetry.io/otel/sdk v1.48.0
	go.opentelemetry.io/otel/trace v1.48.0
)

require (
	github.com/99designs/gqlgen v0.17.98 // indirect
	github.com/adrg/xdg v0.5.3 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/grpc-ecosystem/grpc-gateway/v2 v2.34.0 // indirect
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/knqyf263/go-apk-version v0.0.0-20200609155635-041fdbb8563f // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/moby/patternmatcher v0.6.1 // indirect
	github.com/monochromegane/go-gitignore v0.0.0-20200626010858-205db1a8cc00 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/sosodev/duration v1.4.0 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace v1.47.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/sdk/log v1.47.0 // indirect
	go.opentelemetry.io/otel/sdk/metric v1.48.0 // indirect
	go.opentelemetry.io/proto/otlp v1.11.1 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20261118221215-c8830f628b3f // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261202194610-22e8acf14972 // indirect
	google.golang.org/grpc v1.86.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	github.com/khrisrichardson/khres/modules/dagger/dagger/pkg => ../../../modules/dagger/dagger/pkg
	github.com/khrisrichardson/khres/modules/golang/go/pkg => ../../../modules/golang/go/pkg
	github.com/khrisrichardson/khres/modules/google/osv.dev/pkg => ../../../modules/google/osv.dev/pkg
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg => ../../../modules/khrisrichardson/khres/pkg
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg => ../../../modules/kptdev/krm-functions-catalog/pkg
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize => ../../../modules/kubernetes-sigs/kustomize
	github.com/khrisrichardson/khres/modules/mvdan/sh/pkg => ../../../modules/mvdan/sh/pkg
	github.com/khrisrichardson/khres/modules/siderolabs/omni/pkg => ../../../modules/siderolabs/omni/pkg
	github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg => ../../../modules/siderolabs/talos/pkg
	github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg => ../../../modules/wolfi-dev/os/pkg
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg => ../../../modules/yaml/go-yaml/pkg
)
