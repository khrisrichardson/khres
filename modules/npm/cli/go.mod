module github.com/khrisrichardson/khres/modules/npm/cli

go 1.27.0

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	github.com/khrisrichardson/khres/modules/git/git => ../../git/git
	github.com/khrisrichardson/khres/modules/golang/go/pkg => ../../golang/go/pkg
	github.com/khrisrichardson/khres/modules/google/osv.dev/pkg => ../../google/osv.dev/pkg
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine => ../../khrisrichardson/khres/engine
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg => ../../khrisrichardson/khres/pkg
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg => ../../kptdev/krm-functions-catalog/pkg
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize => ../../kubernetes-sigs/kustomize
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg => ../../yaml/go-yaml/pkg
)

require (
	github.com/Masterminds/semver/v3 v3.5.0
	github.com/khrisrichardson/khres/modules/git/git v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/golang/go/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/google/osv.dev/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize v0.0.0-00010101000000-000000000000
	k8s.io/apimachinery v0.38.0
	k8s.io/klog/v2 v2.140.0
	k8s.io/kube-openapi v0.0.0-20261124193638-7c5f465a2be7
	sigs.k8s.io/kustomize/kyaml v0.21.3
)

require (
	dario.cat/mergo v1.0.2 // indirect
	github.com/Microsoft/go-winio v0.6.4 // indirect
	github.com/ProtonMail/go-crypto v1.5.2 // indirect
	github.com/agext/levenshtein v1.2.3 // indirect
	github.com/apparentlymart/go-textseg/v15 v15.0.0 // indirect
	github.com/apparentlymart/go-textseg/v17 v17.0.1 // indirect
	github.com/cenkalti/backoff/v5 v5.0.3 // indirect
	github.com/cli/go-gh/v2 v2.17.1 // indirect
	github.com/cli/safeexec v1.0.1 // indirect
	github.com/cloudflare/circl v1.6.5 // indirect
	github.com/containerd/typeurl/v2 v2.3.0 // indirect
	github.com/coreos/go-systemd/v22 v22.7.0 // indirect
	github.com/cyphar/filepath-securejoin v0.7.0 // indirect
	github.com/emirpasic/gods v1.18.1 // indirect
	github.com/fxamacker/cbor/v2 v2.10.0 // indirect
	github.com/go-errors/errors v1.5.1 // indirect
	github.com/go-git/gcfg v1.5.1-0.20230307220236-3a3c6141e376 // indirect
	github.com/go-git/go-billy/v5 v5.9.2 // indirect
	github.com/go-git/go-git/v5 v5.19.5 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-openapi/jsonpointer v1.0.3 // indirect
	github.com/go-openapi/jsonreference v1.0.3 // indirect
	github.com/go-openapi/swag/conv v0.29.2 // indirect
	github.com/go-openapi/swag/jsonutils v0.29.2 // indirect
	github.com/go-openapi/swag/pools v0.29.2 // indirect
	github.com/go-openapi/swag/typeutils v0.29.2 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/google/gnostic-models v0.7.1 // indirect
	github.com/hashicorp/hcl/v2 v2.26.0 // indirect
	github.com/jbenet/go-context v0.0.0-20150711004518-d14ea06fba99 // indirect
	github.com/kevinburke/ssh_config v1.6.0 // indirect
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg v0.0.0-00010101000000-000000000000 // indirect
	github.com/kptdev/kpt/api v1.1.1 // indirect
	github.com/kptdev/krm-functions-catalog/functions/go/apply-setters v0.3.2 // indirect
	github.com/mitchellh/go-wordwrap v1.0.1 // indirect
	github.com/moby/buildkit v0.35.2 // indirect
	github.com/moby/patternmatcher v0.6.1 // indirect
	github.com/monochromegane/go-gitignore v0.0.0-20200626010858-205db1a8cc00 // indirect
	github.com/package-url/packageurl-go v0.1.7 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/pjbgf/sha1cd v0.8.0 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/planetscale/vtprotobuf v0.6.1-0.20240319094008-0393e58bdf10 // indirect
	github.com/sergi/go-diff v1.4.5 // indirect
	github.com/skeema/knownhosts v1.3.3 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	github.com/xanzy/ssh-agent v0.3.3 // indirect
	github.com/xlab/treeprint v1.2.0 // indirect
	github.com/zclconf/go-cty v1.19.0 // indirect
	go.yaml.in/yaml/v2 v2.4.5 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/crypto v0.60.0 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/tools v0.53.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	gopkg.in/inf.v0 v0.9.1 // indirect
	gopkg.in/warnings.v0 v0.1.2 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
	k8s.io/utils v0.0.0-20261023123148-ca04ba58ecab // indirect
	mvdan.cc/sh/v3 v3.15.0 // indirect
	sigs.k8s.io/json v0.0.0-20260909141634-11ed52e25bc5 // indirect
	sigs.k8s.io/randfill v1.0.0 // indirect
	sigs.k8s.io/structured-merge-diff/v7 v7.0.1 // indirect
	sigs.k8s.io/yaml v1.6.0 // indirect
)
