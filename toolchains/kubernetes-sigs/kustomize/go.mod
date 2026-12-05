module github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize

go 1.27.4

require (
	github.com/Masterminds/semver/v3 v3.5.0
	github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/toolchains/yaml/go-yaml/pkg v0.0.0-00010101000000-000000000000
	github.com/kptdev/krm-functions-catalog/functions/go/apply-setters v0.3.1
	github.com/stretchr/testify v1.12.1
	go.yaml.in/yaml/v3 v3.0.6
	golang.org/x/sync v0.25.0
	k8s.io/apimachinery v0.37.3
	k8s.io/klog/v2 v2.140.0
	k8s.io/kube-openapi v0.0.0-20261124193638-7c5f465a2be7
	sigs.k8s.io/kustomize/kyaml v0.21.3
	sigs.k8s.io/yaml v1.6.0
)

require (
	github.com/go-errors/errors v1.5.1 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-openapi/jsonpointer v1.0.3 // indirect
	github.com/go-openapi/jsonreference v1.0.3 // indirect
	github.com/go-openapi/swag/conv v0.29.2 // indirect
	github.com/go-openapi/swag/jsonutils v0.29.2 // indirect
	github.com/go-openapi/swag/pools v0.29.2 // indirect
	github.com/go-openapi/swag/typeutils v0.29.2 // indirect
	github.com/google/gnostic-models v0.7.1 // indirect
	github.com/kptdev/kpt/api v1.1.0 // indirect
	github.com/monochromegane/go-gitignore v0.0.0-20200626010858-205db1a8cc00 // indirect
	github.com/xlab/treeprint v1.2.0 // indirect
	go.yaml.in/yaml/v2 v2.4.5 // indirect
	golang.org/x/sys v0.50.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	k8s.io/utils v0.0.0-20261023123148-ca04ba58ecab // indirect
)

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg => ../../kptdev/krm-functions-catalog/pkg
	github.com/khrisrichardson/khres/toolchains/yaml/go-yaml/pkg => ../../yaml/go-yaml/pkg
)
