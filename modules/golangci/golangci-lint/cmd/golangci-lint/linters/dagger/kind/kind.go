// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package kind is a golangci-lint module plugin that holds each Dagger
// module of this workspace to the contract of its kind.
//
// A module's kind is the last word of its name. A validate module holds checks
// and no generator; a transform or generate module holds generators and no
// check; and every other module, a tool, a runtime or a service, holds no
// check, since its checks belong in its project's validate module, and its
// generators write only its own directory, through the WithDaggerModuleFile or
// WithDaggerModuleDirectory of their declaration.Files, since a generator that
// writes elsewhere does a job for the project and belongs in its transform
// module.
//
// A module that wraps a tool, one whose main object has a Ctr, the container
// with the tool as its entrypoint, or whose New takes a source, takes its
// source only through New(source, path, args), each optional and in that order,
// after the context if it takes one, never through a method such as WithSource;
// and reports the version it pins through Pinned. One with a Ctr can be rebuilt
// around another container through WithCtr; one without builds its container
// when it runs, as a tool whose install its own generator writes must, since an
// install that fails on a stale lock would otherwise fail that generator too.
// So every module of a kind is used the same way, whether dagger-generate wrote
// it or a person did.
//
// A module that runs a service, one whose main object has a Service method,
// binds the same way as every other: Service takes nothing but the context,
// since what a run needs goes to New; New takes the name the service is bound
// under as host, whose default is the module's name; and the main object gives
// that name as Host and the address callers reach it at as URL, so no caller
// spells its port. Any module that runs something with the engine's root
// capabilities says why, in the function's doc comment or in a comment of its
// body that names the root capabilities.
//
// A check or generator of any module reads the workspace only through the
// declaration.Files it declares, so what it declares it reads is all it can
// read; reads.go gives the rule.
package kind

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"github.com/golangci/plugin-module-register/register"
	"github.com/iancoleman/strcase"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/khrisrichardson/khres/modules/golangci/golangci-lint/cmd/golangci-lint/linters/internal/directive"
)

//nolint:gochecknoinits // a golangci-lint module plugin registers itself in init
func init() {
	register.Plugin("daggerkind", New)
}

// Analyzer reports where a Dagger module breaks the contract of its kind.
var Analyzer = &analysis.Analyzer{
	Name: "daggerkind",
	Doc:  "checks that a Dagger module keeps the contract of its kind",
	Run:  run,
}

// plugin is the golangci-lint module plugin.
type plugin struct{}

// New returns the plugin; it takes no settings.
func New(any) (register.LinterPlugin, error) {
	return plugin{}, nil
}

// BuildAnalyzers returns the plugin's analyzer.
func (plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{Analyzer}, nil
}

// GetLoadMode returns the load mode the analyzer needs: types, to tell a
// dagger.Container or a context.Context from a name that looks like one, and to
// resolve the function a generator returns.
func (plugin) GetLoadMode() string {
	return register.LoadModeTypesInfo
}

const (
	// modulePrefix begins the Go module path of every Dagger module.
	modulePrefix = "dagger/"
	// sdkCore is the Dagger Go SDK's package of core types.
	sdkCore = "dagger.io/dagger/core"
	// declarationPackage is the library whose Files a module writes its own
	// directory with.
	declarationPackage = "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
)

var (
	// roles are the kinds of module that do a job for their project, rather
	// than build or run one of its tools.
	roles = []string{"generate", "transform", "validate"}

	// toolParams are the parameters a tool module's New takes, in this order,
	// each optional: the source it runs against, the directory inside it to run
	// from, and the tool's arguments. A tool takes a prefix of them.
	toolParams = []string{"source", "path", "args"}

	// sourceSetters are the methods that would give a tool module a second way
	// to take its source, on its main object or on any type it returns.
	sourceSetters = []string{"WithSource", "WithDirectory"}

	// moduleWriters are the methods of declaration.Files that write the calling
	// module's own directory, and nothing else.
	moduleWriters = []string{"WithDaggerModuleFile", "WithDaggerModuleDirectory"}

	// serviceFields are the string fields a service module's main object
	// gives callers: the name it is bound under, and the address they reach
	// it at.
	serviceFields = []string{"Host", "URL"}
)

const (
	// serviceMethod is the method of a service module's main object that
	// returns its service.
	serviceMethod = "Service"
	// hostParam is the parameter of a service module's New that names the
	// host it is bound under.
	hostParam = "host"
	// rootCapabilities is the option that runs a container with the engine's
	// root capabilities, and rootReason what a comment giving the reason
	// names.
	rootCapabilities = "InsecureRootCapabilities"
	rootReason       = "root capabilities"
)

// module is what the contract reads from a Dagger module's package.
type module struct {
	name   string
	object *types.TypeName // the main object, nil when the package has none
	checks []*ast.FuncDecl // functions marked +check
	gens   []*ast.FuncDecl // functions marked +generate
	newFn  *ast.FuncDecl   // New, nil when there is none
	// setters are the methods, of any type, that would set a source.
	setters []*ast.FuncDecl
}

func run(pass *analysis.Pass) (any, error) {
	name, ok := moduleName(pass.Pkg)
	if !ok {
		return nil, nil //nolint:nilnil // an analyzer with no result returns nil, nil
	}

	m := read(pass, name)
	reportRootCapabilities(pass)
	reportWorkspaceReads(pass, &m)

	role := roleOf(name)
	switch {
	case role == "validate":
		for _, fn := range m.gens {
			pass.Reportf(fn.Name.Pos(), "%s is a generator: a validate module holds none", fn.Name.Name)
		}
	case role != "":
		for _, fn := range m.checks {
			pass.Reportf(fn.Name.Pos(), "%s is a check: a %s module holds none", fn.Name.Name, role)
		}
	default:
		for _, fn := range m.checks {
			pass.Reportf(fn.Name.Pos(),
				"%s is a check: it belongs in its project's validate module", fn.Name.Name)
		}

		for _, fn := range m.gens {
			reportForeignWrites(pass, fn)
		}

		if m.hasCtr() || slices.Contains(m.newParams(pass), toolParams[0]) {
			reportTool(pass, &m)
		}

		if m.service(pass) != nil {
			reportService(pass, &m)
		}
	}

	return nil, nil //nolint:nilnil // an analyzer with no result returns nil, nil
}

// moduleName returns the name of the Dagger module pkg is, and whether it is
// one: a main package, at dagger/<name>, that imports its generated
// dagger/<name>/internal/dagger.
func moduleName(pkg *types.Package) (string, bool) {
	name, ok := strings.CutPrefix(pkg.Path(), modulePrefix)
	if !ok || pkg.Name() != "main" {
		return "", false
	}

	for _, imp := range pkg.Imports() {
		if imp.Path() == pkg.Path()+"/internal/dagger" {
			return name, true
		}
	}

	return "", false
}

// roleOf returns the role of the module name, the last word of its name when
// that is a role, or "".
func roleOf(name string) string {
	last := name[strings.LastIndex(name, "-")+1:]
	if slices.Contains(roles, last) {
		return last
	}

	return ""
}

// read returns the module name, read from the package pass analyzes.
func read(pass *analysis.Pass, name string) module {
	m := module{name: name}
	if obj, ok := pass.Pkg.Scope().Lookup(strcase.ToCamel(name)).(*types.TypeName); ok {
		m.object = obj
	}

	for _, file := range pass.Files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}

			switch {
			case directive.Has(fn.Doc, directive.Check):
				m.checks = append(m.checks, fn)
			case directive.Has(fn.Doc, directive.Generate):
				m.gens = append(m.gens, fn)
			}

			switch {
			case fn.Recv == nil && fn.Name.Name == "New":
				m.newFn = fn
			case fn.Recv != nil && slices.Contains(sourceSetters, fn.Name.Name):
				m.setters = append(m.setters, fn)
			}
		}
	}

	return m
}

// hasCtr reports whether the main object has a Ctr field that is a
// *dagger.Container.
func (m *module) hasCtr() bool {
	if m.object == nil {
		return false
	}

	st, ok := m.object.Type().Underlying().(*types.Struct)
	if !ok {
		return false
	}

	for field := range st.Fields() {
		if field.Name() == "Ctr" && isDagger(field.Type(), m.name, "Container") {
			return true
		}
	}

	return false
}

// newParams returns the names of New's parameters but a context, nil when the
// module has no New.
func (m *module) newParams(pass *analysis.Pass) []string {
	if m.newFn == nil {
		return nil
	}

	sig, ok := pass.TypesInfo.Defs[m.newFn.Name].Type().(*types.Signature)
	if !ok {
		return nil
	}

	params := []string{}

	for p := range sig.Params().Variables() {
		if !isContext(p.Type()) {
			params = append(params, p.Name())
		}
	}

	return params
}

// reportTool reports how a tool module breaks the tool contract.
func reportTool(pass *analysis.Pass, m *module) {
	if m.newFn == nil {
		if m.object != nil {
			pass.Reportf(m.object.Pos(), "%s wraps a tool: a tool module has a New", m.object.Name())
		}

		return
	}

	params := m.newParams(pass)
	if len(params) > len(toolParams) || !slices.Equal(params, toolParams[:len(params)]) {
		pass.Reportf(m.newFn.Name.Pos(), "New takes (%s): a tool module's New takes a prefix of (%s)",
			strings.Join(params, ", "), strings.Join(toolParams, ", "))
	}

	for _, fn := range m.setters {
		pass.Reportf(fn.Name.Pos(), "%s: a tool module takes its source through New", fn.Name.Name)
	}

	if m.object == nil {
		return
	}

	methods := types.NewMethodSet(types.NewPointer(m.object.Type()))
	if methods.Lookup(m.object.Pkg(), "Pinned") == nil {
		pass.Reportf(m.object.Pos(), "%s wraps a tool: a tool module has Pinned", m.object.Name())
	}

	if m.hasCtr() && methods.Lookup(m.object.Pkg(), "WithCtr") == nil {
		pass.Reportf(m.object.Pos(), "%s has a Ctr: a tool module with a Ctr has WithCtr",
			m.object.Name())
	}
}

// service returns the main object's Service method when it returns a
// *dagger.Service, and nil otherwise.
func (m *module) service(pass *analysis.Pass) *types.Func {
	if m.object == nil {
		return nil
	}

	sel := types.NewMethodSet(types.NewPointer(m.object.Type())).Lookup(pass.Pkg, serviceMethod)
	if sel == nil {
		return nil
	}

	fn, _ := sel.Obj().(*types.Func)
	if fn == nil {
		return nil
	}
	// A tool's binding for a subcommand named service, such as tool
	// service, returns a command, not a server.
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Results().Len() == 0 ||
		!isDagger(sig.Results().At(0).Type(), m.name, "Service") {
		return nil
	}

	return fn
}

// reportService reports how a service module breaks the service contract.
func reportService(pass *analysis.Pass, m *module) {
	sig, ok := m.service(pass).Type().(*types.Signature)
	if ok {
		for p := range sig.Params().Variables() {
			if !isContext(p.Type()) {
				pass.Reportf(m.service(pass).Pos(), "%s takes %s: a service's %s takes nothing; "+
					"what a run needs goes to New", serviceMethod, p.Name(), serviceMethod)

				break
			}
		}
	}

	st, _ := m.object.Type().Underlying().(*types.Struct)
	for _, want := range serviceFields {
		if !hasStringField(st, want) {
			pass.Reportf(m.object.Pos(), "%s runs a service: it gives callers %s, a string field",
				m.object.Name(), want)
		}
	}

	if m.newFn == nil {
		pass.Reportf(m.object.Pos(), "%s runs a service: it has a New that takes %s",
			m.object.Name(), hostParam)

		return
	}

	if def, ok := paramDefault(pass, m.newFn, hostParam); !ok || def != m.name {
		pass.Reportf(m.newFn.Name.Pos(), "New takes %s, optional, whose default is the module's name, %q",
			hostParam, m.name)
	}
}

// hasStringField reports whether st has a string field named name.
func hasStringField(st *types.Struct, name string) bool {
	if st == nil {
		return false
	}

	for field := range st.Fields() {
		if field.Name() == name {
			basic, ok := field.Type().Underlying().(*types.Basic)

			return ok && basic.Kind() == types.String
		}
	}

	return false
}

// paramDefault returns the +default fn's parameter name has, read from the
// comments between it and the parameter before it, unquoted, and whether it
// has one.
func paramDefault(pass *analysis.Pass, fn *ast.FuncDecl, name string) (string, bool) {
	from := fn.Type.Params.Opening
	for _, field := range fn.Type.Params.List {
		for _, ident := range field.Names {
			if ident.Name != name {
				continue
			}

			for _, group := range fileOf(pass, fn).Comments {
				if group.Pos() < from || group.End() > ident.Pos() {
					continue
				}

				for _, c := range group.List {
					text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
					if def, ok := strings.CutPrefix(text, "+default="); ok {
						return strings.Trim(def, `"`), true
					}
				}
			}

			return "", false
		}

		from = field.End()
	}

	return "", false
}

// fileOf returns the file of pass that holds node.
func fileOf(pass *analysis.Pass, node ast.Node) *ast.File {
	for _, file := range pass.Files {
		if file.Pos() <= node.Pos() && node.End() <= file.End() {
			return file
		}
	}

	return &ast.File{}
}

// reportRootCapabilities reports each InsecureRootCapabilities set to true in
// a function whose doc comment and body comments never name the root
// capabilities, so the reason is not given.
func reportRootCapabilities(pass *analysis.Pass) {
	for _, file := range pass.Files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || explainsRoot(file, fn) {
				continue
			}

			ast.Inspect(fn.Body, func(n ast.Node) bool {
				kv, ok := n.(*ast.KeyValueExpr)
				if !ok {
					return true
				}

				key, isIdent := kv.Key.(*ast.Ident)

				val, isTrue := kv.Value.(*ast.Ident)
				if isIdent && key.Name == rootCapabilities && isTrue && val.Name == "true" {
					pass.Reportf(kv.Pos(), "%s runs with the engine's %s: say why, in a comment that names them",
						fn.Name.Name, rootReason)
				}

				return true
			})
		}
	}
}

// explainsRoot reports whether fn's doc comment, or a comment in its body,
// names the root capabilities.
func explainsRoot(file *ast.File, fn *ast.FuncDecl) bool {
	if fn.Doc != nil && names(fn.Doc, rootReason) {
		return true
	}

	for _, group := range file.Comments {
		if group.Pos() >= fn.Body.Pos() && group.End() <= fn.Body.End() && names(group, rootReason) {
			return true
		}
	}

	return false
}

// names reports whether the comment group holds phrase, whatever lines it
// is wrapped across.
func names(group *ast.CommentGroup, phrase string) bool {
	return strings.Contains(strings.Join(strings.Fields(group.Text()), " "), phrase)
}

// reportForeignWrites reports each return of the generator fn whose change is
// not one that writes only the module's own directory.
func reportForeignWrites(pass *analysis.Pass, fn *ast.FuncDecl) {
	if fn.Body == nil {
		return
	}

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(n.Results) == 0 || isNil(pass, n.Results[0]) || writesOwnModule(pass, n.Results[0]) {
				return true
			}

			pass.Reportf(n.Pos(), "%s is a generator of a module that does no job for its project: "+
				"it returns the %s of its declaration.%s, which writes only the module's own directory",
				fn.Name.Name, strings.Join(moduleWriters, " or "), filesType)
		}

		return true
	})
}

// writesOwnModule reports whether expr calls one of the moduleWriters.
func writesOwnModule(pass *analysis.Pass, expr ast.Expr) bool {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok {
		return false
	}

	fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)

	return ok && isFilesMethod(fn) && slices.Contains(moduleWriters, fn.Name())
}

// isNil reports whether expr is the predeclared nil.
func isNil(pass *analysis.Pass, expr ast.Expr) bool {
	tv, ok := pass.TypesInfo.Types[expr]

	return ok && tv.IsNil()
}

// isDagger reports whether t is a pointer to the type name of the module's
// generated dagger package, or of the SDK's core package, whose types it
// aliases.
func isDagger(t types.Type, module, name string) bool {
	ptr, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return false
	}

	named, ok := types.Unalias(ptr.Elem()).(*types.Named)
	if !ok || named.Obj().Name() != name || named.Obj().Pkg() == nil {
		return false
	}

	path := named.Obj().Pkg().Path()

	return path == modulePrefix+module+"/internal/dagger" || path == sdkCore
}

// isContext reports whether t is context.Context, which Dagger passes to any
// function that asks for it and is no parameter of the module's API.
func isContext(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)

	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "context" &&
		named.Obj().Name() == "Context"
}
