// Package parser discovers smap registration calls and Map/MapE call sites in
// Go syntax trees.
package parser

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"

	"github.com/janghanul090801/smap/analyzer"
	"github.com/janghanul090801/smap/diagnostics"
	"golang.org/x/tools/go/packages"
)

// Kind identifies a declaration discovered in source.
type Kind int

const (
	// KindRegister is a whole-struct converter declaration.
	KindRegister Kind = iota
	// KindField is a destination field resolver declaration.
	KindField
	// KindFieldPath is a destination field source-path declaration.
	KindFieldPath
	// KindType is a reusable type converter declaration.
	KindType
	// KindMap is a Map/MapE/MustMap call site.
	KindMap
)

func (k Kind) String() string {
	switch k {
	case KindRegister:
		return "Register"
	case KindField:
		return "RegisterField"
	case KindFieldPath:
		return "RegisterFieldPath"
	case KindType:
		return "RegisterType"
	case KindMap:
		return "Map"
	default:
		return "unknown"
	}
}

// FuncRef identifies a converter or resolver function.
type FuncRef struct {
	Kind FuncKind
	Obj  *types.Func
	Lit  *ast.FuncLit
	Sig  *types.Signature
	Pos  token.Position

	// The fields below are populated for function literals so the emitter can
	// copy the literal into the generated file.
	Fset    *token.FileSet
	Info    *types.Info
	Pkg     *types.Package
	Imports map[string]string // import path -> alias used by the literal
}

// FuncKind distinguishes named functions from function literals.
type FuncKind int

const (
	// FuncNamed is a reference to a package-level function.
	FuncNamed FuncKind = iota
	// FuncLiteral is an inline func literal.
	FuncLiteral
)

// Declaration is a single discovered registration or call site.
type Declaration struct {
	Kind        Kind
	Pos         token.Position
	Source      types.Type
	Destination types.Type
	Field       string
	SourcePath  string
	Func        *FuncRef
}

// Options controls which declarations are collected.
type Options struct {
	Registrations bool
	MapCalls      bool
}

// Discover scans a loaded package.
func Discover(pkg *packages.Package, smapPath string, opts Options) ([]Declaration, diagnostics.List) {
	var diag diagnostics.List
	if pkg == nil || pkg.Types == nil || pkg.TypesInfo == nil || pkg.Fset == nil {
		diag.Errorf("cannot analyze package: missing type information")
		return nil, diag
	}

	var out []Declaration
	for _, file := range pkg.Syntax {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			decl, ok, stop := inspectCall(pkg, file, call, smapPath, opts, &diag)
			if stop {
				return false
			}
			if ok {
				out = append(out, decl)
			}
			return true
		})
	}
	return out, diag
}

func inspectCall(pkg *packages.Package, file *ast.File, call *ast.CallExpr, smapPath string, opts Options, diag *diagnostics.List) (Declaration, bool, bool) {
	fun, typeArgs := unwrapIndex(call.Fun)

	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return Declaration{}, false, false
	}

	obj, ok := pkg.TypesInfo.Uses[sel.Sel].(*types.Func)
	if !ok || obj.Pkg() == nil || obj.Pkg().Path() != smapPath {
		return Declaration{}, false, false
	}
	sig, _ := obj.Type().(*types.Signature)
	if sig == nil || sig.Recv() != nil {
		return Declaration{}, false, false
	}

	pos := pkg.Fset.Position(call.Pos())
	name := obj.Name()

	switch name {
	case "Register", "RegisterField", "RegisterFieldPath", "RegisterType", "Map", "MapE", "MustMap":
		if len(typeArgs) == 0 {
			diag.Add(pos, "smap.%s requires explicit type arguments; type inference is not supported by the generator", name)
			return Declaration{}, false, false
		}
	}

	switch name {
	case "Register":
		if !opts.Registrations {
			return Declaration{}, false, false
		}
		if len(typeArgs) != 2 {
			diag.Add(pos, "smap.Register requires exactly two type arguments: Register[Source, Destination]")
			return Declaration{}, false, false
		}
		if len(call.Args) != 1 {
			diag.Add(pos, "smap.Register requires exactly one converter argument")
			return Declaration{}, false, false
		}
		source, ok1 := typeOfExpr(pkg.TypesInfo, typeArgs[0])
		dest, ok2 := typeOfExpr(pkg.TypesInfo, typeArgs[1])
		if !ok1 || !ok2 {
			diag.Add(pos, "cannot resolve smap.Register type arguments")
			return Declaration{}, false, false
		}
		ref, err := resolveFuncRef(pkg, file, call.Args[0])
		if err != "" {
			diag.Add(pos, "smap.Register: %s", err)
			return Declaration{}, false, false
		}
		return Declaration{Kind: KindRegister, Pos: pos, Source: source, Destination: dest, Func: ref}, true, false

	case "RegisterField":
		if !opts.Registrations {
			return Declaration{}, false, false
		}
		if len(typeArgs) != 2 {
			diag.Add(pos, "smap.RegisterField requires two explicit type arguments: RegisterField[Source, Destination](field, resolver)")
			return Declaration{}, false, false
		}
		if len(call.Args) != 2 {
			diag.Add(pos, "smap.RegisterField requires a destination field name and a resolver")
			return Declaration{}, false, false
		}
		source, ok1 := typeOfExpr(pkg.TypesInfo, typeArgs[0])
		dest, ok2 := typeOfExpr(pkg.TypesInfo, typeArgs[1])
		if !ok1 || !ok2 {
			diag.Add(pos, "cannot resolve smap.RegisterField type arguments")
			return Declaration{}, false, false
		}
		field, ok := stringConstant(pkg.TypesInfo, call.Args[0])
		if !ok {
			diag.Add(pos, "smap.RegisterField destination field must be a string constant")
			return Declaration{}, false, false
		}
		ref, err := resolveFuncRef(pkg, file, call.Args[1])
		if err != "" {
			diag.Add(pos, "smap.RegisterField: %s", err)
			return Declaration{}, false, false
		}
		return Declaration{Kind: KindField, Pos: pos, Source: source, Destination: dest, Field: field, Func: ref}, true, false

	case "RegisterFieldPath":
		if !opts.Registrations {
			return Declaration{}, false, false
		}
		if len(typeArgs) != 2 {
			diag.Add(pos, "smap.RegisterFieldPath requires two explicit type arguments: RegisterFieldPath[Source, Destination](field, path)")
			return Declaration{}, false, false
		}
		if len(call.Args) != 2 {
			diag.Add(pos, "smap.RegisterFieldPath requires a destination field name and a source path")
			return Declaration{}, false, false
		}
		source, ok1 := typeOfExpr(pkg.TypesInfo, typeArgs[0])
		dest, ok2 := typeOfExpr(pkg.TypesInfo, typeArgs[1])
		if !ok1 || !ok2 {
			diag.Add(pos, "cannot resolve smap.RegisterFieldPath type arguments")
			return Declaration{}, false, false
		}
		field, ok := stringConstant(pkg.TypesInfo, call.Args[0])
		if !ok {
			diag.Add(pos, "smap.RegisterFieldPath destination field must be a string constant")
			return Declaration{}, false, false
		}
		sourcePath, ok := stringConstant(pkg.TypesInfo, call.Args[1])
		if !ok {
			diag.Add(pos, "smap.RegisterFieldPath source path must be a string constant")
			return Declaration{}, false, false
		}
		return Declaration{Kind: KindFieldPath, Pos: pos, Source: source, Destination: dest, Field: field, SourcePath: sourcePath}, true, false

	case "RegisterType":
		if !opts.Registrations {
			return Declaration{}, false, false
		}
		if len(typeArgs) != 2 {
			diag.Add(pos, "smap.RegisterType requires exactly two type arguments: RegisterType[Source, Destination]")
			return Declaration{}, false, false
		}
		if len(call.Args) != 1 {
			diag.Add(pos, "smap.RegisterType requires exactly one converter argument")
			return Declaration{}, false, false
		}
		source, ok1 := typeOfExpr(pkg.TypesInfo, typeArgs[0])
		dest, ok2 := typeOfExpr(pkg.TypesInfo, typeArgs[1])
		if !ok1 || !ok2 {
			diag.Add(pos, "cannot resolve smap.RegisterType type arguments")
			return Declaration{}, false, false
		}
		ref, err := resolveFuncRef(pkg, file, call.Args[0])
		if err != "" {
			diag.Add(pos, "smap.RegisterType: %s", err)
			return Declaration{}, false, false
		}
		return Declaration{Kind: KindType, Pos: pos, Source: source, Destination: dest, Func: ref}, true, false

	case "Map", "MapE", "MustMap":
		if !opts.MapCalls {
			return Declaration{}, false, false
		}
		if len(typeArgs) != 1 {
			diag.Add(pos, "smap.%s requires exactly one destination type argument", name)
			return Declaration{}, false, false
		}
		if len(call.Args) != 1 {
			diag.Add(pos, "smap.%s requires exactly one source argument", name)
			return Declaration{}, false, false
		}
		dest, ok := typeOfExpr(pkg.TypesInfo, typeArgs[0])
		if !ok {
			diag.Add(pos, "cannot resolve smap.%s destination type argument", name)
			return Declaration{}, false, false
		}
		source := pkg.TypesInfo.TypeOf(call.Args[0])
		if source == nil {
			diag.Add(pos, "cannot infer the source type passed to smap.%s", name)
			return Declaration{}, false, false
		}
		if basic, ok := source.(*types.Basic); ok && basic.Info()&types.IsUntyped != 0 {
			diag.Add(pos, "source argument to smap.%s has untyped type %s; use a typed value", name, basic.Name())
			return Declaration{}, false, false
		}
		if analyzer.ContainsTypeParam(source) || analyzer.ContainsTypeParam(dest) {
			diag.Add(pos, "smap.%s uses a type parameter; the source and destination must be concrete types", name)
			return Declaration{}, false, false
		}
		return Declaration{Kind: KindMap, Pos: pos, Source: source, Destination: dest}, true, false
	}

	return Declaration{}, false, false
}

func unwrapIndex(expr ast.Expr) (ast.Expr, []ast.Expr) {
	switch e := expr.(type) {
	case *ast.IndexListExpr:
		return e.X, e.Indices
	case *ast.IndexExpr:
		return e.X, []ast.Expr{e.Index}
	default:
		return expr, nil
	}
}

func typeOfExpr(info *types.Info, expr ast.Expr) (types.Type, bool) {
	tv, ok := info.Types[expr]
	if !ok || tv.Type == nil {
		return nil, false
	}
	return tv.Type, true
}

func stringConstant(info *types.Info, expr ast.Expr) (string, bool) {
	tv, ok := info.Types[expr]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

func resolveFuncRef(pkg *packages.Package, file *ast.File, expr ast.Expr) (*FuncRef, string) {
	expr = unparen(expr)
	pos := pkg.Fset.Position(expr.Pos())

	switch e := expr.(type) {
	case *ast.FuncLit:
		sig, ok := pkg.TypesInfo.TypeOf(e).(*types.Signature)
		if !ok {
			return nil, "cannot resolve resolver/converter function type"
		}
		imports, msg := validateLiteral(pkg, e)
		if msg != "" {
			return nil, msg
		}
		return &FuncRef{
			Kind:    FuncLiteral,
			Lit:     e,
			Sig:     sig,
			Pos:     pos,
			Fset:    pkg.Fset,
			Info:    pkg.TypesInfo,
			Pkg:     pkg.Types,
			Imports: imports,
		}, ""

	case *ast.Ident:
		obj, ok := pkg.TypesInfo.Uses[e].(*types.Func)
		if !ok {
			return nil, fmt.Sprintf("%s is not a function", e.Name)
		}
		return namedFuncRef(pkg, obj, pos)

	case *ast.SelectorExpr:
		id, ok := e.X.(*ast.Ident)
		if !ok {
			return nil, "only package-level function references are supported"
		}
		if _, ok := pkg.TypesInfo.Uses[id].(*types.PkgName); !ok {
			return nil, "method expressions and method values are not supported; use a package-level function"
		}
		obj, ok := pkg.TypesInfo.Uses[e.Sel].(*types.Func)
		if !ok {
			return nil, fmt.Sprintf("%s is not a function", e.Sel.Name)
		}
		return namedFuncRef(pkg, obj, pos)

	case *ast.IndexExpr, *ast.IndexListExpr:
		return nil, "generic function instantiations are not supported; wrap the call in a package-level function"

	default:
		return nil, "only direct function references and inline function literals are supported"
	}
}

func namedFuncRef(pkg *packages.Package, obj *types.Func, pos token.Position) (*FuncRef, string) {
	sig, ok := obj.Type().(*types.Signature)
	if !ok || sig == nil {
		return nil, fmt.Sprintf("%s has no function signature", obj.Name())
	}
	if sig.TypeParams().Len() > 0 {
		return nil, "generic functions are not supported; wrap the call in a non-generic function"
	}
	if obj.Pkg() == nil {
		return nil, "built-in functions cannot be used as converters or resolvers"
	}
	if !obj.Exported() && obj.Pkg().Path() != pkg.Types.Path() {
		return nil, fmt.Sprintf("function %s is not exported from package %s", obj.Name(), obj.Pkg().Path())
	}
	return &FuncRef{Kind: FuncNamed, Obj: obj, Sig: sig, Pos: pos}, ""
}

func unparen(expr ast.Expr) ast.Expr {
	for {
		p, ok := expr.(*ast.ParenExpr)
		if !ok {
			return expr
		}
		expr = p.X
	}
}

// validateLiteral checks that an inline function does not capture local
// variables and collects the imports it needs.
func validateLiteral(pkg *packages.Package, lit *ast.FuncLit) (map[string]string, string) {
	imports := make(map[string]string)
	var stack []ast.Node
	var problem string

	ast.Inspect(lit, func(n ast.Node) bool {
		if problem != "" {
			return false
		}
		if n == nil {
			stack = stack[:len(stack)-1]
			return false
		}

		var parent ast.Node
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}

		if id, ok := n.(*ast.Ident); ok {
			obj := pkg.TypesInfo.Uses[id]
			if pkgName, ok := obj.(*types.PkgName); ok {
				path := pkgName.Imported().Path()
				if old, exists := imports[path]; exists && old != id.Name {
					problem = fmt.Sprintf("package %s is referenced with two different names (%s and %s)", path, old, id.Name)
					return false
				}
				imports[path] = id.Name
			} else if obj != nil {
				if v, ok := obj.(*types.Var); ok && !v.IsField() {
					if v.Parent() != pkg.Types.Scope() && !(v.Pos() >= lit.Pos() && v.Pos() <= lit.End()) {
						problem = fmt.Sprintf("inline function literal captures local variable %s; use a package-level function instead", v.Name())
						return false
					}
				}
				if _, ok := obj.(*types.TypeName); ok && obj.Pkg() == pkg.Types && obj.Parent() != pkg.Types.Scope() && !(obj.Pos() >= lit.Pos() && obj.Pos() <= lit.End()) {
					problem = fmt.Sprintf("inline function literal references local type %s; use a package-level type instead", obj.Name())
					return false
				}
				if _, ok := obj.(*types.Const); ok && obj.Pkg() == pkg.Types && obj.Parent() != pkg.Types.Scope() && !(obj.Pos() >= lit.Pos() && obj.Pos() <= lit.End()) {
					problem = fmt.Sprintf("inline function literal references local constant %s; use a package-level constant instead", obj.Name())
					return false
				}
				if obj.Pkg() != nil && obj.Pkg().Path() != pkg.Types.Path() && !isSelectorName(parent, id) {
					problem = fmt.Sprintf("inline function literal references %s from a dot-imported package; use a qualified package reference", id.Name)
					return false
				}
			}
		}

		stack = append(stack, n)
		return true
	})

	if problem != "" {
		return nil, problem
	}
	return imports, ""
}

func isSelectorName(parent ast.Node, id *ast.Ident) bool {
	sel, ok := parent.(*ast.SelectorExpr)
	return ok && sel.Sel == id
}
