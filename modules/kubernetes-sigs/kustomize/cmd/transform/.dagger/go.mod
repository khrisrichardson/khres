module dagger/kustomize-transform

go 1.27.5

require (
	dagger.io/dagger v1.0.0
	github.com/Khan/genqlient v0.8.1
	github.com/dagger/otel-go v1.47.1-0.20261124213443-e79f0e10530f
	github.com/dagger/querybuilder v0.0.0-20260402040506-574a5e81cb59
	github.com/google/go-containerregistry v0.22.1
	github.com/khrisrichardson/khres/modules/davidanson/markdownlint-cli2/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/formatter v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg v0.0.0-00010101000000-000000000000
	github.com/vektah/gqlparser/v2 v2.5.67
	go.opentelemetry.io/otel v1.48.0
	go.opentelemetry.io/otel/sdk v1.48.0
	go.opentelemetry.io/otel/trace v1.48.0
	go.yaml.in/yaml/v3 v3.0.6
)

require (
	github.com/99designs/gqlgen v0.17.98 // indirect
	github.com/adrg/xdg v0.5.3 // indirect
	github.com/agext/levenshtein v1.2.3 // indirect
	github.com/apparentlymart/go-textseg/v15 v15.0.0 // indirect
	github.com/apparentlymart/go-textseg/v17 v17.0.1 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/containerd/typeurl/v2 v2.3.0 // indirect
	github.com/coreos/go-systemd/v22 v22.8.0 // indirect
	github.com/go-errors/errors v1.5.1 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-openapi/jsonpointer v1.0.3 // indirect
	github.com/go-openapi/jsonreference v1.0.3 // indirect
	github.com/google/gnostic-models v0.7.1 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/hashicorp/hcl/v2 v2.26.0 // indirect
	github.com/khrisrichardson/khres/modules/dagger/dagger/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/modules/golang/go/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/mitchellh/go-wordwrap v1.0.1 // indirect
	github.com/moby/buildkit v0.35.2 // indirect
	github.com/moby/patternmatcher v0.6.1 // indirect
	github.com/monochromegane/go-gitignore v0.0.0-20200626010858-205db1a8cc00 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/owenrumney/go-sarif/v3 v3.3.2 // indirect
	github.com/package-url/packageurl-go v0.1.7 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/planetscale/vtprotobuf v0.6.1-0.20240319094008-0393e58bdf10 // indirect
	github.com/sosodev/duration v1.4.0 // indirect
	github.com/xeipuuv/gojsonpointer v0.0.0-20180127040702-4e3ac2762d5f // indirect
	github.com/xeipuuv/gojsonreference v0.0.0-20180127040603-bd5ef7bd5415 // indirect
	github.com/xeipuuv/gojsonschema v1.2.0 // indirect
	github.com/xlab/treeprint v1.2.0 // indirect
	github.com/yuin/goldmark v1.8.8 // indirect
	github.com/zclconf/go-cty v1.19.0 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace v1.48.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/sdk/log v1.47.0 // indirect
	go.opentelemetry.io/otel/sdk/metric v1.48.0 // indirect
	go.opentelemetry.io/proto/otlp v1.11.1 // indirect
	go.yaml.in/yaml/v2 v2.4.5 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/tools v0.53.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261012220534-4341edf3f941 // indirect
	google.golang.org/grpc v1.86.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	k8s.io/kube-openapi v0.0.0-20261124193638-7c5f465a2be7 // indirect
	mvdan.cc/sh/v3 v3.15.0 // indirect
	sigs.k8s.io/kustomize/kyaml v0.21.3 // indirect
)

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	github.com/khrisrichardson/khres/modules/dagger/dagger/pkg => ../../../../../dagger/dagger/pkg
	github.com/khrisrichardson/khres/modules/davidanson/markdownlint-cli2/pkg => ../../../../../davidanson/markdownlint-cli2/pkg
	github.com/khrisrichardson/khres/modules/golang/go/pkg => ../../../../../golang/go/pkg
	github.com/khrisrichardson/khres/modules/google/osv.dev/pkg => ../../../../../google/osv.dev/pkg
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine => ../../../../../khrisrichardson/khres/engine
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/formatter => ../../../../../khrisrichardson/khres/formatter
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome => ../../../../../khrisrichardson/khres/outcome
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg => ../../../../../khrisrichardson/khres/pkg
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg => ../../../../../kptdev/krm-functions-catalog/pkg
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize => ../../..
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg => ../../../../../yaml/go-yaml/pkg
)
