module dagger/cosign-validate

go 1.27.5

require (
	dagger.io/dagger v1.0.0
	github.com/Khan/genqlient v0.8.1
	github.com/cyberphone/json-canonicalization v0.0.0-20241213102144-19d51d7fe467
	github.com/dagger/otel-go v1.47.1-0.20261124213443-e79f0e10530f
	github.com/dagger/querybuilder v0.0.0-20260402040506-574a5e81cb59
	github.com/google/certificate-transparency-go v1.4.0
	github.com/google/go-containerregistry v0.22.1
	github.com/khrisrichardson/khres/modules/cli/cli v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/dagger/dagger/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/golang/go/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/google/go-containerregistry v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg v0.0.0-00010101000000-000000000000
	github.com/owenrumney/go-sarif/v3 v3.3.2
	github.com/sigstore/protobuf-specs v0.5.3-0.20261112181914-a84bc5ff572a
	github.com/sigstore/rekor v1.6.6
	github.com/sigstore/sigstore v1.11.4
	github.com/sigstore/sigstore-go v1.4.2
	github.com/vektah/gqlparser/v2 v2.5.67
	go.opentelemetry.io/otel v1.48.0
	go.opentelemetry.io/otel/sdk v1.48.0
	go.opentelemetry.io/otel/trace v1.48.0
	google.golang.org/protobuf v1.36.12
)

require (
	cel.dev/cel-go v0.33.4 // indirect
	cel.dev/expr v0.25.3 // indirect
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/99designs/gqlgen v0.17.94 // indirect
	github.com/adrg/xdg v0.5.3 // indirect
	github.com/agext/levenshtein v1.2.3 // indirect
	github.com/antlr4-go/antlr/v4 v4.13.1 // indirect
	github.com/apparentlymart/go-textseg/v15 v15.0.0 // indirect
	github.com/apparentlymart/go-textseg/v17 v17.0.1 // indirect
	github.com/asaskevich/govalidator v0.0.0-20230301143203-a9d515a09cc2 // indirect
	github.com/blang/semver/v4 v4.0.0 // indirect
	github.com/cenkalti/backoff/v5 v5.0.3 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/containerd/go-cni v1.1.15 // indirect
	github.com/containerd/typeurl/v2 v2.3.0 // indirect
	github.com/containernetworking/cni v1.3.1 // indirect
	github.com/coreos/go-systemd/v22 v22.8.0 // indirect
	github.com/cosi-project/runtime v1.17.1 // indirect
	github.com/digitorus/pkcs7 v0.0.0-20260821105541-05f79448fa77 // indirect
	github.com/digitorus/timestamp v0.0.0-20231217203849-220c5c2851b7 // indirect
	github.com/distribution/reference v0.6.0 // indirect
	github.com/docker/cli v29.10.2+incompatible // indirect
	github.com/docker/docker-credential-helpers v0.9.9 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/gertd/go-pluralize v0.2.1 // indirect
	github.com/go-errors/errors v1.5.1 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-openapi/analysis v1.0.2 // indirect
	github.com/go-openapi/errors v0.22.9 // indirect
	github.com/go-openapi/jsonpointer v1.0.3 // indirect
	github.com/go-openapi/jsonreference v1.0.3 // indirect
	github.com/go-openapi/loads v0.25.4 // indirect
	github.com/go-openapi/runtime v0.33.6 // indirect
	github.com/go-openapi/runtime/server-middleware v0.33.5 // indirect
	github.com/go-openapi/spec v1.0.2 // indirect
	github.com/go-openapi/strfmt v0.27.5 // indirect
	github.com/go-openapi/swag/conv v0.29.3 // indirect
	github.com/go-openapi/swag/fileutils v0.29.3 // indirect
	github.com/go-openapi/swag/jsonutils v0.29.3 // indirect
	github.com/go-openapi/swag/loading v0.29.2 // indirect
	github.com/go-openapi/swag/mangling v0.29.2 // indirect
	github.com/go-openapi/swag/pools v0.29.3 // indirect
	github.com/go-openapi/swag/stringutils v0.29.3 // indirect
	github.com/go-openapi/swag/typeutils v0.29.3 // indirect
	github.com/go-openapi/swag/yamlutils v0.29.2 // indirect
	github.com/go-openapi/validate v1.0.3 // indirect
	github.com/go-viper/mapstructure/v2 v2.5.0 // indirect
	github.com/google/gnostic-models v0.7.1 // indirect
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/grpc-ecosystem/grpc-gateway/v2 v2.34.0 // indirect
	github.com/hashicorp/errwrap v1.1.0 // indirect
	github.com/hashicorp/go-multierror v1.1.1 // indirect
	github.com/hashicorp/hcl/v2 v2.26.0 // indirect
	github.com/in-toto/attestation v1.2.0 // indirect
	github.com/in-toto/in-toto-golang v0.11.0 // indirect
	github.com/jedisct1/go-minisign v0.0.0-20230811132847-661be99b8267 // indirect
	github.com/jsimonetti/rtnetlink/v2 v2.3.1-0.20261201114230-2a87fb8014a4 // indirect
	github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/mdlayher/ethtool v0.7.0 // indirect
	github.com/mdlayher/genetlink v1.4.0 // indirect
	github.com/mdlayher/netlink v1.11.2 // indirect
	github.com/mdlayher/socket v0.8.0 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/mitchellh/go-wordwrap v1.0.1 // indirect
	github.com/mitchellh/mapstructure v1.5.1-0.20231216201459-8508981c8b6c // indirect
	github.com/moby/buildkit v0.35.2 // indirect
	github.com/moby/patternmatcher v0.6.1 // indirect
	github.com/monochromegane/go-gitignore v0.0.0-20200626010858-205db1a8cc00 // indirect
	github.com/oklog/ulid/v2 v2.1.2 // indirect
	github.com/onsi/gomega v1.44.0 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.1 // indirect
	github.com/opencontainers/runtime-spec v1.3.0 // indirect
	github.com/package-url/packageurl-go v0.1.7 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/petermattis/goid v0.0.0-20261202000921-637b57f4e54c // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/planetscale/vtprotobuf v0.6.1-0.20260702190614-8ae5a48058df // indirect
	github.com/ryanuber/go-glob v1.0.0 // indirect
	github.com/sasha-s/go-deadlock v0.3.9 // indirect
	github.com/secure-systems-lab/go-securesystemslib v0.11.1 // indirect
	github.com/shibumi/go-pathspec v1.3.0 // indirect
	github.com/siderolabs/crypto v0.7.1 // indirect
	github.com/siderolabs/gen v0.8.8 // indirect
	github.com/siderolabs/go-pointer v1.0.1 // indirect
	github.com/siderolabs/net v0.4.0 // indirect
	github.com/siderolabs/protoenc v0.2.4 // indirect
	github.com/siderolabs/talos/pkg/machinery v1.15.0 // indirect
	github.com/sigstore/rekor-tiles/v2 v2.4.11 // indirect
	github.com/sigstore/timestamp-authority/v2 v2.2.2 // indirect
	github.com/sirupsen/logrus v1.10.2 // indirect
	github.com/sosodev/duration v1.4.0 // indirect
	github.com/theupdateframework/go-tuf/v2 v2.6.0 // indirect
	github.com/transparency-dev/formats v0.1.1 // indirect
	github.com/transparency-dev/merkle v0.0.2 // indirect
	github.com/xeipuuv/gojsonpointer v0.0.0-20190905194746-02993c407bfb // indirect
	github.com/xeipuuv/gojsonreference v0.0.0-20180127040603-bd5ef7bd5415 // indirect
	github.com/xeipuuv/gojsonschema v1.2.0 // indirect
	github.com/xlab/treeprint v1.2.0 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	github.com/zclconf/go-cty v1.19.0 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace v1.48.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/sdk/log v1.47.0 // indirect
	go.opentelemetry.io/otel/sdk/metric v1.48.0 // indirect
	go.opentelemetry.io/proto/otlp v1.11.1 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.uber.org/zap v1.28.0 // indirect
	go.yaml.in/yaml/v2 v2.4.5 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/exp v0.0.0-20261113113407-e3970619a1a4 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/term v0.49.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	golang.org/x/tools v0.53.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20261208174415-ec42e8b014cb // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261208174415-ec42e8b014cb // indirect
	google.golang.org/grpc v1.86.0 // indirect
	k8s.io/klog/v2 v2.140.0 // indirect
	k8s.io/kube-openapi v0.0.0-20261124193638-7c5f465a2be7 // indirect
	mvdan.cc/sh/v3 v3.15.0 // indirect
	sigs.k8s.io/kustomize/kyaml v0.21.3 // indirect
)

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	github.com/khrisrichardson/khres/modules/cli/cli => ../../../../cli/cli
	github.com/khrisrichardson/khres/modules/coderabbitai/coderabbit => ../../../../coderabbitai/coderabbit
	github.com/khrisrichardson/khres/modules/dagger/dagger/pkg => ../../../../dagger/dagger/pkg
	github.com/khrisrichardson/khres/modules/git/git => ../../../../git/git
	github.com/khrisrichardson/khres/modules/golang/go/pkg => ../../../../golang/go/pkg
	github.com/khrisrichardson/khres/modules/google/go-containerregistry => ../../../../google/go-containerregistry
	github.com/khrisrichardson/khres/modules/google/osv.dev/pkg => ../../../../google/osv.dev/pkg
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine => ../../../../khrisrichardson/khres/engine
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome => ../../../../khrisrichardson/khres/outcome
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg => ../../../../khrisrichardson/khres/pkg
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg => ../../../../kptdev/krm-functions-catalog/pkg
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize => ../../../../kubernetes-sigs/kustomize
	github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg => ../../../../siderolabs/talos/pkg
	github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg => ../../pkg
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg => ../../../../yaml/go-yaml/pkg
)

// The libraries this module's port of Talos code reaches from the publishers
// of its imports, and those the module reaches only through them, held at the
// versions the pinned Talos release builds with, so the port behaves as a
// Talos node does.
replace (
	filippo.io/edwards25519 => filippo.io/edwards25519 v1.2.0
	github.com/asaskevich/govalidator => github.com/asaskevich/govalidator v0.0.0-20230301143203-a9d515a09cc2
	github.com/cenkalti/backoff/v5 => github.com/cenkalti/backoff/v5 v5.0.3
	github.com/cyberphone/json-canonicalization => github.com/cyberphone/json-canonicalization v0.0.0-20261011152517-32a48195b9b2
	github.com/digitorus/pkcs7 => github.com/digitorus/pkcs7 v0.0.0-20261207145846-7cfcfa4eef35
	github.com/digitorus/timestamp => github.com/digitorus/timestamp v0.0.0-20250524132541-c45532741eea
	github.com/go-openapi/analysis => github.com/go-openapi/analysis v1.0.1
	github.com/go-openapi/errors => github.com/go-openapi/errors v0.22.9
	github.com/go-openapi/loads => github.com/go-openapi/loads v0.25.3
	github.com/go-openapi/runtime => github.com/go-openapi/runtime v0.33.4
	github.com/go-openapi/runtime/server-middleware => github.com/go-openapi/runtime/server-middleware v0.33.4
	github.com/go-openapi/spec => github.com/go-openapi/spec v1.0.1
	github.com/go-openapi/strfmt => github.com/go-openapi/strfmt v0.27.4
	github.com/go-openapi/swag/conv => github.com/go-openapi/swag/conv v0.29.3
	github.com/go-openapi/swag/fileutils => github.com/go-openapi/swag/fileutils v0.29.2
	github.com/go-openapi/swag/jsonutils => github.com/go-openapi/swag/jsonutils v0.29.3
	github.com/go-openapi/swag/loading => github.com/go-openapi/swag/loading v0.29.2
	github.com/go-openapi/swag/mangling => github.com/go-openapi/swag/mangling v0.29.2
	github.com/go-openapi/swag/pools => github.com/go-openapi/swag/pools v0.29.3
	github.com/go-openapi/swag/stringutils => github.com/go-openapi/swag/stringutils v0.29.2
	github.com/go-openapi/swag/typeutils => github.com/go-openapi/swag/typeutils v0.29.3
	github.com/go-openapi/swag/yamlutils => github.com/go-openapi/swag/yamlutils v0.29.2
	github.com/go-openapi/validate => github.com/go-openapi/validate v1.0.1
	github.com/go-viper/mapstructure/v2 => github.com/go-viper/mapstructure/v2 v2.5.0
	github.com/google/certificate-transparency-go => github.com/google/certificate-transparency-go v1.5.0
	github.com/google/gnostic-models => github.com/google/gnostic-models v0.7.1
	github.com/google/go-containerregistry => github.com/google/go-containerregistry v0.22.1
	github.com/google/uuid => github.com/google/uuid v1.6.0
	github.com/in-toto/attestation => github.com/in-toto/attestation v1.2.0
	github.com/in-toto/in-toto-golang => github.com/in-toto/in-toto-golang v0.11.0
	github.com/klauspost/compress => github.com/klauspost/compress v1.21.0
	github.com/oklog/ulid/v2 => github.com/oklog/ulid/v2 v2.1.2
	github.com/opencontainers/image-spec => github.com/opencontainers/image-spec v1.1.1
	github.com/secure-systems-lab/go-securesystemslib => github.com/secure-systems-lab/go-securesystemslib v0.11.1
	github.com/shibumi/go-pathspec => github.com/shibumi/go-pathspec v1.3.0
	github.com/sigstore/protobuf-specs => github.com/sigstore/protobuf-specs v0.5.3-0.20261112181914-a84bc5ff572a
	github.com/sigstore/rekor => github.com/sigstore/rekor v1.6.1
	github.com/sigstore/rekor-tiles/v2 => github.com/sigstore/rekor-tiles/v2 v2.4.2
	github.com/sigstore/sigstore => github.com/sigstore/sigstore v1.11.4
	github.com/sigstore/sigstore-go => github.com/sigstore/sigstore-go v1.4.1
	github.com/sigstore/timestamp-authority/v2 => github.com/sigstore/timestamp-authority/v2 v2.2.0
	github.com/theupdateframework/go-tuf/v2 => github.com/theupdateframework/go-tuf/v2 v2.6.0
	github.com/transparency-dev/formats => github.com/transparency-dev/formats v0.1.1
	github.com/transparency-dev/merkle => github.com/transparency-dev/merkle v0.0.2
	github.com/youmark/pkcs8 => github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78
	golang.org/x/crypto => golang.org/x/crypto v0.60.0
	golang.org/x/term => golang.org/x/term v0.48.0
	k8s.io/klog/v2 => k8s.io/klog/v2 v2.140.0
)
