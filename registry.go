package smap

import (
	"reflect"
	"sync"
)

type mapperFunc func(src any) (any, error)

var (
	mappersMu sync.RWMutex
	mappers   = make(map[reflect.Type]mapperFunc)
)

// RegisterMapper registers the dispatcher generated for destination type D.
//
// Generated files call RegisterMapper from an init function. Application code
// should use the registration declarations in register.go instead.
func RegisterMapper[D any](fn func(src any) (D, error)) {
	if fn == nil {
		panic("smap: RegisterMapper called with a nil dispatcher")
	}

	t := reflect.TypeFor[D]()
	wrapped := func(src any) (any, error) {
		return fn(src)
	}

	mappersMu.Lock()
	mappers[t] = wrapped
	mappersMu.Unlock()
}

func lookupMapper(t reflect.Type) (mapperFunc, bool) {
	mappersMu.RLock()
	fn, ok := mappers[t]
	mappersMu.RUnlock()
	return fn, ok
}
