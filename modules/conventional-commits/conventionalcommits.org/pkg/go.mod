module github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg

go 1.27.0

require (
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg v0.0.0-20261217200849-3aa3a439e3ef
	golang.org/x/mod v0.44.0
)

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	github.com/khrisrichardson/khres/modules/golang/go/pkg => ../../../golang/go/pkg
	github.com/khrisrichardson/khres/modules/google/osv.dev/pkg => ../../../google/osv.dev/pkg
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine => ../../../khrisrichardson/khres/engine
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg => ../../../khrisrichardson/khres/pkg
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg => ../../../kptdev/krm-functions-catalog/pkg
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize => ../../../kubernetes-sigs/kustomize
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg => ../../../yaml/go-yaml/pkg
)
