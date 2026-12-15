package smap

import "fmt"

// NilPathError reports a nil pointer encountered while evaluating a registered
// source path.
type NilPathError struct {
	// Path is the dot-separated path prefix that evaluated to nil.
	Path string
}

func (e *NilPathError) Error() string {
	return fmt.Sprintf("smap: source path %q is nil", e.Path)
}

// MustPath panics with a *NilPathError.
//
// Generated code calls MustPath when an intermediate pointer in a
// RegisterFieldPath declaration is nil. MapE converts this panic into a
// returned *NilPathError; Map and MustMap let it propagate as a panic.
//
// It is exported for use by generated code and is not intended to be called by
// application code directly.
func MustPath(path string) {
	panic(&NilPathError{Path: path})
}
