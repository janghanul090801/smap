package smap

import (
	"fmt"
	"reflect"
)

// Map maps src to the destination type D.
//
// It panics if no mapping was generated for the source/destination pair or if
// the generated mapper returns an error. Use MapE when the caller needs to
// handle unsupported mappings without panicking.
func Map[D any](src any) D {
	dst, err := MapE[D](src)
	if err != nil {
		panic(err)
	}
	return dst
}

// MustMap is an alias for Map.
func MustMap[D any](src any) D {
	return Map[D](src)
}

// MapE maps src to the destination type D and returns an error when the mapping
// cannot be performed.
//
// A nil intermediate pointer in a RegisterFieldPath declaration is returned as
// a *NilPathError. Panics from user converters or resolvers are not recovered.
//
// The destination type is used to look up the static mapper emitted by the smap
// generator. Only this type lookup uses reflection; field selection and
// conversion are performed entirely by generated code.
func MapE[D any](src any) (dst D, err error) {
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}
		pathErr, ok := recovered.(*NilPathError)
		if !ok {
			panic(recovered)
		}
		var zero D
		dst = zero
		err = pathErr
	}()

	dstType := reflect.TypeFor[D]()
	fn, ok := lookupMapper(dstType)
	if !ok {
		var zero D
		return zero, &MappingError{
			Destination: typeName(dstType),
			Source:      sourceName(src),
			Reason:      "no generated mapper is registered for the destination type; run go generate or import the package containing the mapping declarations",
		}
	}

	out, callErr := fn(src)
	if callErr != nil {
		var zero D
		return zero, callErr
	}

	mapped, ok := out.(D)
	if !ok {
		var zero D
		return zero, &MappingError{
			Destination: typeName(dstType),
			Source:      sourceName(src),
			Reason:      fmt.Sprintf("generated mapper returned %T", out),
		}
	}
	return mapped, nil
}

// MappingError describes a mapping that could not be performed.
type MappingError struct {
	// Destination is the requested destination type.
	Destination string
	// Source is the runtime source type.
	Source string
	// Reason explains why the mapping failed.
	Reason string
}

func (e *MappingError) Error() string {
	return fmt.Sprintf("smap: cannot map %s to %s: %s", e.Source, e.Destination, e.Reason)
}

// NewUnsupportedSourceError builds the error returned by generated dispatchers
// when they receive a source type that was not seen by the generator.
//
// It is exported for use by generated code and is not intended to be called by
// application code directly.
func NewUnsupportedSourceError(destination string, src any) error {
	return &MappingError{
		Destination: destination,
		Source:      sourceName(src),
		Reason:      "unsupported source type for this destination",
	}
}

func sourceName(src any) string {
	if src == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%T", src)
}

func typeName(t reflect.Type) string {
	if t == nil {
		return "<unknown>"
	}
	return t.String()
}
