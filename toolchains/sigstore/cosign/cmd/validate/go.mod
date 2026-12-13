module dagger/cosign-validate

go 1.27.5

require (
	dagger.io/dagger v1.0.0-beta.32
	github.com/Khan/genqlient v0.8.1
	github.com/dagger/otel-go v1.47.1-0.20261124213443-e79f0e10530f
	github.com/dagger/querybuilder v0.0.0-20260402040506-574a5e81cb59
	github.com/google/go-containerregistry v0.22.1
	github.com/khrisrichardson/khres/toolchains/cli/cli v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/toolchains/siderolabs/talos/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/toolchains/sigstore/cosign/pkg v0.0.0-00010101000000-000000000000
	github.com/sigstore/cosign/v3 v3.1.3
	github.com/sigstore/sigstore v1.11.4
	github.com/sigstore/sigstore-go v1.4.1
	github.com/vektah/gqlparser/v2 v2.5.65
	go.opentelemetry.io/otel v1.48.0
	go.opentelemetry.io/otel/sdk v1.48.0
	go.opentelemetry.io/otel/trace v1.48.0
)

require (
	github.com/99designs/gqlgen v0.17.94 // indirect
	github.com/Azure/go-ansiterm v0.0.0-20250102033503-faa5f7b0171c // indirect
	github.com/Masterminds/semver/v3 v3.5.0 // indirect
	github.com/ProtonMail/go-crypto v1.5.2 // indirect
	github.com/adrg/xdg v0.5.3 // indirect
	github.com/asaskevich/govalidator v0.0.0-20230301143203-a9d515a09cc2 // indirect
	github.com/cenkalti/backoff/v5 v5.0.3 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/cloudflare/circl v1.6.5 // indirect
	github.com/coreos/go-oidc/v3 v3.21.0 // indirect
	github.com/cyberphone/json-canonicalization v0.0.0-20241213102144-19d51d7fe467 // indirect
	github.com/digitorus/pkcs7 v0.0.0-20260821105541-05f79448fa77 // indirect
	github.com/digitorus/timestamp v0.0.0-20231217203849-220c5c2851b7 // indirect
	github.com/docker/cli v29.7.2+incompatible // indirect
	github.com/docker/docker-credential-helpers v0.9.5 // indirect
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/fxamacker/cbor/v2 v2.10.0 // indirect
	github.com/go-chi/chi/v5 v5.5.0 // indirect
	github.com/go-errors/errors v1.5.1 // indirect
	github.com/go-jose/go-jose/v4 v4.1.9 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-openapi/analysis v1.0.1 // indirect
	github.com/go-openapi/errors v0.22.9 // indirect
	github.com/go-openapi/jsonpointer v1.0.3 // indirect
	github.com/go-openapi/jsonreference v1.0.3 // indirect
	github.com/go-openapi/loads v0.25.3 // indirect
	github.com/go-openapi/runtime v0.33.4 // indirect
	github.com/go-openapi/runtime/server-middleware v0.33.4 // indirect
	github.com/go-openapi/spec v1.0.1 // indirect
	github.com/go-openapi/strfmt v0.27.4 // indirect
	github.com/go-openapi/swag/conv v0.29.2 // indirect
	github.com/go-openapi/swag/fileutils v0.29.2 // indirect
	github.com/go-openapi/swag/jsonutils v0.29.2 // indirect
	github.com/go-openapi/swag/loading v0.29.2 // indirect
	github.com/go-openapi/swag/mangling v0.29.2 // indirect
	github.com/go-openapi/swag/pools v0.29.2 // indirect
	github.com/go-openapi/swag/stringutils v0.29.2 // indirect
	github.com/go-openapi/swag/typeutils v0.29.2 // indirect
	github.com/go-openapi/swag/yamlutils v0.29.2 // indirect
	github.com/go-openapi/validate v1.0.1 // indirect
	github.com/go-viper/mapstructure/v2 v2.5.0 // indirect
	github.com/golang/snappy v1.0.0 // indirect
	github.com/google/certificate-transparency-go v1.4.0 // indirect
	github.com/google/gnostic-models v0.7.1 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/grpc-ecosystem/grpc-gateway/v2 v2.33.0 // indirect
	github.com/hashicorp/go-cleanhttp v0.5.2 // indirect
	github.com/hashicorp/go-retryablehttp v0.7.8 // indirect
	github.com/in-toto/attestation v1.2.0 // indirect
	github.com/in-toto/in-toto-golang v0.11.0 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/jedisct1/go-minisign v0.0.0-20230811132847-661be99b8267 // indirect
	github.com/json-iterator/go v1.1.12 // indirect
	github.com/khrisrichardson/khres/toolchains/coderabbitai/coderabbit v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/toolchains/google/go-containerregistry v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/toolchains/yaml/go-yaml/pkg v0.0.0-00010101000000-000000000000 // indirect
	// above what cosign v3.1.3 requires: GO-2026-6865, reachable here per govulncheck
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/moby/term v0.5.2 // indirect
	github.com/modern-go/concurrent v0.0.0-20180306012644-bacd9c7ef1dd // indirect
	github.com/modern-go/reflect2 v1.0.3-0.20250322232337-35a7c28c31ee // indirect
	github.com/monochromegane/go-gitignore v0.0.0-20200626010858-205db1a8cc00 // indirect
	github.com/nozzle/throttler v0.0.0-20180817012639-2ea982251481 // indirect
	github.com/oklog/ulid/v2 v2.1.2 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.1 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/pkg/browser v0.0.0-20240102092130-5ac0b6a4141c // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/ryanuber/go-glob v1.0.0 // indirect
	github.com/sassoftware/relic/v8 v8.2.0 // indirect
	github.com/secure-systems-lab/go-securesystemslib v0.11.1 // indirect
	github.com/shibumi/go-pathspec v1.3.0 // indirect
	github.com/sigstore/protobuf-specs v0.5.3-0.20261112181914-a84bc5ff572a // indirect
	// above what cosign v3.1.3 requires: from v1.6, its PGP support uses
	// ProtonMail's maintained openpgp, not golang.org/x/crypto/openpgp, which
	// GO-2026-5932 calls unmaintained and unsafe by design and will never fix
	github.com/sigstore/rekor v1.6.5 // indirect
	github.com/sigstore/rekor-tiles/v2 v2.4.2 // indirect
	github.com/sigstore/timestamp-authority/v2 v2.2.0 // indirect
	github.com/sirupsen/logrus v1.10.2 // indirect
	github.com/sosodev/duration v1.4.0 // indirect
	github.com/spf13/cobra v1.10.2 // indirect
	github.com/spf13/pflag v1.1.0 // indirect
	github.com/syndtr/goleveldb v1.0.1-0.20220721030215-126854af5e6d // indirect
	github.com/theupdateframework/go-tuf v0.7.0 // indirect
	github.com/theupdateframework/go-tuf/v2 v2.4.2 // indirect
	github.com/transparency-dev/formats v0.1.1 // indirect
	github.com/transparency-dev/merkle v0.0.2 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	github.com/xlab/treeprint v1.2.0 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace v1.47.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/sdk/log v1.47.0 // indirect
	go.opentelemetry.io/otel/sdk/metric v1.48.0 // indirect
	go.opentelemetry.io/proto/otlp v1.11.0 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.uber.org/zap v1.28.0 // indirect
	go.yaml.in/yaml/v2 v2.4.5 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/crypto v0.60.0 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/oauth2 v0.37.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/term v0.48.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20261026165753-2ffab32bce7e // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261019180522-ce908d29299b // indirect
	google.golang.org/grpc v1.85.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	gopkg.in/inf.v0 v0.9.1 // indirect
	k8s.io/apimachinery v0.37.4 // indirect
	k8s.io/klog/v2 v2.140.0 // indirect
	k8s.io/kube-openapi v0.0.0-20261124193638-7c5f465a2be7 // indirect
	k8s.io/utils v0.0.0-20261023123148-ca04ba58ecab // indirect
	sigs.k8s.io/json v0.0.0-20260909141634-11ed52e25bc5 // indirect
	sigs.k8s.io/kustomize/kyaml v0.21.3 // indirect
	sigs.k8s.io/randfill v1.0.0 // indirect
	sigs.k8s.io/structured-merge-diff/v6 v6.4.2 // indirect
	sigs.k8s.io/yaml v1.6.0 // indirect
)

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	github.com/khrisrichardson/khres/toolchains/cli/cli => ../../../../cli/cli
	github.com/khrisrichardson/khres/toolchains/coderabbitai/coderabbit => ../../../../coderabbitai/coderabbit
	github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg => ../../../../dagger/dagger/pkg
	github.com/khrisrichardson/khres/toolchains/git/git => ../../../../git/git
	github.com/khrisrichardson/khres/toolchains/golang/go/pkg => ../../../../golang/go/pkg
	github.com/khrisrichardson/khres/toolchains/google/go-containerregistry => ../../../../google/go-containerregistry
	github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg => ../../../../kptdev/krm-functions-catalog/pkg
	github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize => ../../../../kubernetes-sigs/kustomize
	github.com/khrisrichardson/khres/toolchains/siderolabs/omni/pkg => ../../../../siderolabs/omni/pkg
	github.com/khrisrichardson/khres/toolchains/siderolabs/talos/pkg => ../../../../siderolabs/talos/pkg
	github.com/khrisrichardson/khres/toolchains/sigstore/cosign/pkg => ../../pkg
	github.com/khrisrichardson/khres/toolchains/yaml/go-yaml/pkg => ../../../../yaml/go-yaml/pkg
)

// The libraries this module's port of Talos code reaches from the publishers
// of its imports, held at the versions the pinned Talos release builds with,
// so the port behaves as a Talos node does.
replace (
	github.com/google/certificate-transparency-go => github.com/google/certificate-transparency-go v1.3.3
	github.com/google/gnostic-models => github.com/google/gnostic-models v0.7.1
	github.com/google/go-containerregistry => github.com/google/go-containerregistry v0.21.9
	github.com/google/uuid => github.com/google/uuid v1.6.0
	github.com/sigstore/cosign/v3 => github.com/sigstore/cosign/v3 v3.1.3
	github.com/sigstore/protobuf-specs => github.com/sigstore/protobuf-specs v0.5.1
	github.com/sigstore/rekor => github.com/sigstore/rekor v1.5.4
	github.com/sigstore/rekor-tiles/v2 => github.com/sigstore/rekor-tiles/v2 v2.3.0
	github.com/sigstore/sigstore => github.com/sigstore/sigstore v1.10.9
	github.com/sigstore/sigstore-go => github.com/sigstore/sigstore-go v1.3.0
	github.com/sigstore/timestamp-authority/v2 => github.com/sigstore/timestamp-authority/v2 v2.1.3
)
