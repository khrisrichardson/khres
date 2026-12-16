module github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg

go 1.27.5

require (
	github.com/khrisrichardson/khres/modules/dagger/dagger/pkg v0.0.0-00010101000000-000000000000
	go.yaml.in/yaml/v3 v3.0.6
)

require github.com/moby/patternmatcher v0.6.1 // indirect

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	github.com/khrisrichardson/khres/modules/dagger/dagger/pkg => ../../../dagger/dagger/pkg
	github.com/khrisrichardson/khres/modules/golang/go/pkg => ../../../golang/go/pkg
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg => ../../../kptdev/krm-functions-catalog/pkg
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize => ../../../kubernetes-sigs/kustomize
	github.com/khrisrichardson/khres/modules/siderolabs/omni/pkg => ../../../siderolabs/omni/pkg
	github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg => ../../../siderolabs/talos/pkg
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg => ../../../yaml/go-yaml/pkg
)
