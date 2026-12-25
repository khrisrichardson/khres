module dagger/kustomize

go 1.27.5

require (
	dagger.io/dagger v1.0.0
	github.com/Khan/genqlient v0.8.1
	github.com/dagger/otel-go v1.47.1-0.20261124213443-e79f0e10530f
	github.com/dagger/querybuilder v0.0.0-20260402040506-574a5e81cb59
	github.com/google/go-containerregistry v0.22.1
	github.com/khrisrichardson/khres/modules/golang/go/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/golang/vuln/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg v0.0.0-00010101000000-000000000000
	github.com/package-url/packageurl-go v0.1.7
	github.com/vektah/gqlparser/v2 v2.5.67
	go.opentelemetry.io/otel v1.48.0
	go.opentelemetry.io/otel/sdk v1.48.0
	go.opentelemetry.io/otel/trace v1.48.0
	go.uber.org/goleak v1.3.0
	go.yaml.in/yaml/v3 v3.0.6
	golang.org/x/mod v0.44.0
	sigs.k8s.io/kustomize/kyaml v0.21.3
)

require (
	github.com/99designs/gqlgen v0.17.98 // indirect
	github.com/CycloneDX/cyclonedx-go v0.12.0 // indirect
	github.com/Masterminds/semver/v3 v3.5.0 // indirect
	github.com/adrg/xdg v0.5.3 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/docker/cli v29.7.2+incompatible // indirect
	github.com/docker/docker-credential-helpers v0.9.3 // indirect
	github.com/go-errors/errors v1.5.1 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-openapi/jsonpointer v1.0.3 // indirect
	github.com/go-openapi/jsonreference v1.0.3 // indirect
	github.com/go-openapi/swag/conv v0.29.3 // indirect
	github.com/go-openapi/swag/jsonutils v0.29.3 // indirect
	github.com/go-openapi/swag/pools v0.29.3 // indirect
	github.com/go-openapi/swag/typeutils v0.29.3 // indirect
	github.com/google/gnostic-models v0.7.1 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/in-toto/attestation v1.2.0 // indirect
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/klauspost/compress v1.20.2 // indirect
	github.com/kptdev/kpt/api v1.1.1 // indirect
	github.com/kptdev/krm-functions-catalog/functions/go/apply-setters v0.3.2 // indirect
	github.com/kr/text v0.2.0 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/moby/patternmatcher v0.6.1 // indirect
	github.com/monochromegane/go-gitignore v0.0.0-20200626010858-205db1a8cc00 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.1 // indirect
	github.com/openvex/go-vex v0.2.10 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/sirupsen/logrus v1.9.4 // indirect
	github.com/sosodev/duration v1.4.0 // indirect
	github.com/xlab/treeprint v1.2.0 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace v1.47.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/sdk/log v1.47.0 // indirect
	go.opentelemetry.io/otel/sdk/metric v1.48.0 // indirect
	go.opentelemetry.io/proto/otlp v1.11.1 // indirect
	go.yaml.in/yaml/v2 v2.4.5 // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261202194610-22e8acf14972 // indirect
	google.golang.org/grpc v1.86.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
	gotest.tools/v3 v3.5.2 // indirect
	k8s.io/apimachinery v0.38.0 // indirect
	k8s.io/klog/v2 v2.140.0 // indirect
	k8s.io/kube-openapi v0.0.0-20261124193638-7c5f465a2be7 // indirect
	k8s.io/utils v0.0.0-20261023123148-ca04ba58ecab // indirect
	sigs.k8s.io/yaml v1.6.0 // indirect
)

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	github.com/khrisrichardson/khres/modules/cli/cli => ../../../../cli/cli
	github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit => ../../../../coderabbitai/coderabbit
	github.com/khrisrichardson/khres/modules/git/git => ../../../../git/git
	github.com/khrisrichardson/khres/modules/golang/go/pkg => ../../../../golang/go/pkg
	github.com/khrisrichardson/khres/modules/golang/vuln/pkg => ../../../../golang/vuln/pkg
	github.com/khrisrichardson/khres/modules/google/go-containerregistry => ../../../../google/go-containerregistry
	github.com/khrisrichardson/khres/modules/google/osv.dev/pkg => ../../../../google/osv.dev/pkg
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine => ../../../../khrisrichardson/khres/engine
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg => ../../../../khrisrichardson/khres/pkg
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg => ../../../../kptdev/krm-functions-catalog/pkg
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize => ../..
	github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg => ../../../../sigstore/cosign/pkg
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg => ../../../../yaml/go-yaml/pkg
)
