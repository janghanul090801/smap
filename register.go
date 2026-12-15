// Package smap provides static struct-to-struct mapping generated from
// ordinary Go registration calls.
//
// Mapping rules are declared in normal Go code:
//
//	func init() {
//		smap.Register[*ent.User, domain.User](toDomainUser)
//		smap.RegisterField[*ent.User, domain.User]("FullName", resolveFullName)
//		smap.RegisterFieldPath[*ent.User, domain.User]("Profile", "Edges.Profile")
//		smap.RegisterType[int, string](strconv.Itoa)
//	}
//
// The registration functions below are intentionally no-ops at runtime. The
// smap generator reads these calls from the AST and emits static mapping code.
// See the cmd/smap command and the generator package.
package smap

// ImportPath is the canonical import path of this module. The generator uses it
// to identify registration calls and to emit imports in generated files.
const ImportPath = "github.com/janghanul090801/smap"

// Register declares a whole-struct converter from S to D.
//
// The converter must have the shape func(S) D. A whole-struct converter takes
// precedence over field rules and automatic field mapping for the S -> D
// type pair.
//
// Register is a compile-time declaration for the generator. It does nothing at
// runtime.
func Register[S, D any](converter func(S) D) {
	_ = converter
}

// RegisterField declares a resolver for one destination field of the S -> D
// mapping.
//
// The resolver receives the whole source value and must return a value
// assignable to the named destination field:
//
//	smap.RegisterField[*ent.User, domain.User]("FullName", resolveFullName)
//
// The resolver's input and return types are checked by the Go compiler. The
// generator additionally verifies that the return type matches the destination
// field.
//
// RegisterField is a compile-time declaration for the generator. It does
// nothing at runtime.
func RegisterField[S, D any, V any](destinationField string, resolver func(S) V) {
	_, _ = destinationField, resolver
}

// RegisterFieldPath maps one destination field of the S -> D mapping from an
// explicit, dot-separated source path:
//
//	smap.RegisterFieldPath[*ent.User, domain.User]("Profile", "Edges.Profile")
//
// A source path reads an already-loaded value from the source. The path may
// start from a pointer source value, and intermediate segments may be structs
// or pointers to structs. Generated code checks each intermediate pointer; a
// nil value is returned by MapE as a *NilPathError and panics through Map and
// MustMap. The final value is converted statically when possible, and otherwise
// mapped recursively through the generated Map dispatcher. No database query is
// generated.
//
// RegisterFieldPath is a compile-time declaration for the generator. It does
// nothing at runtime.
func RegisterFieldPath[S, D any](destinationField, sourcePath string) {
	_, _ = destinationField, sourcePath
}

// RegisterType declares a reusable conversion from A to B.
//
// The converter must have the shape func(A) B. It is applied when a source
// field of type A maps to a destination field of type B and no field rule was
// declared for that destination field.
//
// RegisterType is a compile-time declaration for the generator. It does
// nothing at runtime.
func RegisterType[A, B any](converter func(A) B) {
	_ = converter
}
