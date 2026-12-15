// Package analyzer contains type inspection helpers shared by the resolver and
// emitter.
package analyzer

import (
	"fmt"
	"go/types"
	"reflect"
	"strings"
)

// Unalias resolves type aliases to their target type.
func Unalias(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	return types.Unalias(t)
}

// Key returns a stable, fully qualified key for a type.
func Key(t types.Type) string {
	if t == nil {
		return "<nil>"
	}
	return types.TypeString(Unalias(t), func(p *types.Package) string {
		return p.Path()
	})
}

// DisplayName returns a human-readable type name using package names rather
// than full import paths.
func DisplayName(t types.Type) string {
	if t == nil {
		return "<nil>"
	}
	return types.TypeString(Unalias(t), func(p *types.Package) string {
		return p.Name()
	})
}

// TypeString renders t using the supplied qualifier.
func TypeString(t types.Type, qualifier types.Qualifier) string {
	return types.TypeString(Unalias(t), qualifier)
}

// Pointer returns the pointer type and true when t is a pointer.
func Pointer(t types.Type) (*types.Pointer, bool) {
	p, ok := Unalias(t).(*types.Pointer)
	return p, ok
}

// Slice returns the slice type and true when t is a slice.
func Slice(t types.Type) (*types.Slice, bool) {
	s, ok := Unalias(t).(*types.Slice)
	return s, ok
}

// Array returns the array type and true when t is an array.
func Array(t types.Type) (*types.Array, bool) {
	a, ok := Unalias(t).(*types.Array)
	return a, ok
}

// Map returns the map type and true when t is a map.
func Map(t types.Type) (*types.Map, bool) {
	m, ok := Unalias(t).(*types.Map)
	return m, ok
}

// StructOf returns the struct underlying t. Pointer types are not
// dereferenced.
func StructOf(t types.Type) (*types.Struct, bool) {
	s, ok := Unalias(t).Underlying().(*types.Struct)
	return s, ok
}

// StructValue reports whether t is a struct or a named type with a struct
// underlying type.
func StructValue(t types.Type) bool {
	_, ok := StructOf(t)
	return ok
}

// Deref removes one pointer layer.
func Deref(t types.Type) types.Type {
	if p, ok := Pointer(t); ok {
		return p.Elem()
	}
	return t
}

// Signature returns the signature of t when t is a function type.
func Signature(t types.Type) (*types.Signature, bool) {
	s, ok := Unalias(t).(*types.Signature)
	return s, ok
}

// SignatureMatches checks a one-argument, one-result function signature.
// The parameter must be identical to source and the result assignable to
// destination.
func SignatureMatches(sig *types.Signature, source, destination types.Type) bool {
	if sig == nil || sig.TypeParams().Len() != 0 || sig.Recv() != nil {
		return false
	}
	if sig.Params().Len() != 1 || sig.Results().Len() != 1 {
		return false
	}
	if !types.Identical(sig.Params().At(0).Type(), source) {
		return false
	}
	return types.AssignableTo(sig.Results().At(0).Type(), destination)
}

// ConverterSignature validates a converter used for whole-struct or type
// conversion.
func ConverterSignature(sig *types.Signature, source, destination types.Type) bool {
	return SignatureMatches(sig, source, destination)
}

// ResolverSignature validates a field resolver. The source value must be
// assignable to the resolver parameter and the result assignable to the
// destination field.
func ResolverSignature(sig *types.Signature, source, field types.Type) bool {
	if sig == nil || sig.TypeParams().Len() != 0 || sig.Recv() != nil {
		return false
	}
	if sig.Params().Len() != 1 || sig.Results().Len() != 1 {
		return false
	}
	if !types.AssignableTo(source, sig.Params().At(0).Type()) {
		return false
	}
	return types.AssignableTo(sig.Results().At(0).Type(), field)
}

// FindField returns the direct field with the given name, ignoring embedded
// promotion.
func FindField(s *types.Struct, name string) (*types.Var, bool) {
	for f := range s.Fields() {
		f := f
		if f.Name() == name {
			return f, true
		}
	}
	return nil, false
}

// FindSourceField returns a direct source field that is accessible from the
// given package path.
func FindSourceField(s *types.Struct, name, fromPath string) (*types.Var, bool) {
	f, ok := FindField(s, name)
	if !ok {
		return nil, false
	}
	if !Accessible(f, fromPath) {
		return nil, false
	}
	return f, true
}

// Accessible reports whether an object can be referenced from a package.
func Accessible(obj types.Object, fromPath string) bool {
	if obj == nil {
		return false
	}
	if obj.Exported() {
		return true
	}
	return obj.Pkg() != nil && obj.Pkg().Path() == fromPath
}

// TypeAccessible reports whether a type can be named from a package without
// referencing unexported identifiers.
func TypeAccessible(t types.Type, fromPath string) bool {
	return typeAccessible(Unalias(t), fromPath, make(map[types.Type]bool))
}

func typeAccessible(t types.Type, fromPath string, seen map[types.Type]bool) bool {
	if t == nil {
		return false
	}
	t = Unalias(t)
	if seen[t] {
		return true
	}
	seen[t] = true

	switch u := t.(type) {
	case *types.Basic:
		return true
	case *types.Pointer:
		return typeAccessible(u.Elem(), fromPath, seen)
	case *types.Slice:
		return typeAccessible(u.Elem(), fromPath, seen)
	case *types.Array:
		return typeAccessible(u.Elem(), fromPath, seen)
	case *types.Map:
		return typeAccessible(u.Key(), fromPath, seen) && typeAccessible(u.Elem(), fromPath, seen)
	case *types.Chan:
		return typeAccessible(u.Elem(), fromPath, seen)
	case *types.Signature:
		for v := range u.Params().Variables() {
			if !typeAccessible(v.Type(), fromPath, seen) {
				return false
			}
		}
		for v := range u.Results().Variables() {
			if !typeAccessible(v.Type(), fromPath, seen) {
				return false
			}
		}
		return true
	case *types.Named:
		obj := u.Obj()
		if !Accessible(obj, fromPath) {
			return false
		}
		for t := range u.TypeArgs().Types() {
			if !typeAccessible(t, fromPath, seen) {
				return false
			}
		}
		return true
	case *types.Struct:
		for f := range u.Fields() {
			f := f
			if !Accessible(f, fromPath) {
				return false
			}
			if !typeAccessible(f.Type(), fromPath, seen) {
				return false
			}
		}
		return true
	case *types.Interface:
		for method := range u.Methods() {
			if !Accessible(method, fromPath) {
				return false
			}
		}
		return true
	case *types.TypeParam:
		return false
	case *types.Tuple:
		for v := range u.Variables() {
			if !typeAccessible(v.Type(), fromPath, seen) {
				return false
			}
		}
		return true
	case *types.Alias:
		return typeAccessible(types.Unalias(u), fromPath, seen)
	case *types.Union:
		for term := range u.Terms() {
			if !typeAccessible(term.Type(), fromPath, seen) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// IsSimple reports whether t is a predeclared basic type.
func IsSimple(t types.Type) bool {
	_, ok := Unalias(t).(*types.Basic)
	return ok
}

// Assignable is a nil-safe wrapper around types.AssignableTo.
func Assignable(source, destination types.Type) bool {
	return source != nil && destination != nil && types.AssignableTo(source, destination)
}

// Identical is a nil-safe wrapper around types.Identical.
func Identical(a, b types.Type) bool {
	return a != nil && b != nil && types.Identical(a, b)
}

// ContainsTypeParam reports whether t contains a type parameter.
func ContainsTypeParam(t types.Type) bool {
	seen := make(map[types.Type]bool)
	var visit func(types.Type) bool
	visit = func(t types.Type) bool {
		if t == nil {
			return false
		}
		t = Unalias(t)
		if seen[t] {
			return false
		}
		seen[t] = true
		switch u := t.(type) {
		case *types.TypeParam:
			return true
		case *types.Pointer:
			return visit(u.Elem())
		case *types.Slice:
			return visit(u.Elem())
		case *types.Array:
			return visit(u.Elem())
		case *types.Map:
			return visit(u.Key()) || visit(u.Elem())
		case *types.Chan:
			return visit(u.Elem())
		case *types.Signature:
			for v := range u.Params().Variables() {
				if visit(v.Type()) {
					return true
				}
			}
			for v := range u.Results().Variables() {
				if visit(v.Type()) {
					return true
				}
			}
			return false
		case *types.Named:
			for t := range u.TypeArgs().Types() {
				if visit(t) {
					return true
				}
			}
			return false
		case *types.Struct:
			for field := range u.Fields() {
				if visit(field.Type()) {
					return true
				}
			}
			return false
		default:
			return false
		}
	}
	return visit(t)
}

// SanitizeIdent converts s into a valid Go identifier fragment.
func SanitizeIdent(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "Value"
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "T" + out
	}
	return out
}

// TypeLabel returns a compact identifier-friendly label for t.
func TypeLabel(t types.Type) string {
	t = Unalias(t)
	switch u := t.(type) {
	case *types.Pointer:
		return "Ptr" + TypeLabel(u.Elem())
	case *types.Slice:
		return "Slice" + TypeLabel(u.Elem())
	case *types.Array:
		return fmt.Sprintf("Array%d%s", u.Len(), TypeLabel(u.Elem()))
	case *types.Map:
		return "Map" + TypeLabel(u.Key()) + "To" + TypeLabel(u.Elem())
	case *types.Named:
		name := u.Obj().Name()
		if p := u.Obj().Pkg(); p != nil {
			name = p.Name() + "_" + name
		}
		if u.TypeArgs().Len() > 0 {
			for t := range u.TypeArgs().Types() {
				name += "_" + TypeLabel(t)
			}
		}
		return SanitizeIdent(name)
	case *types.Basic:
		return SanitizeIdent(u.Name())
	case *types.Interface:
		if u.Empty() {
			return "Any"
		}
		return "Interface"
	default:
		return SanitizeIdent(types.TypeString(u, func(p *types.Package) string { return p.Name() }))
	}
}

// HashString returns a short stable hash for names.
func HashString(s string) string {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	var h uint64 = offset64
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime64
	}
	return fmt.Sprintf("%08x", h)
}

// KindName names the reflect kind for diagnostics.
func KindName(t types.Type) string {
	if t == nil {
		return "<nil>"
	}
	return reflect.TypeOf(t).String()
}
