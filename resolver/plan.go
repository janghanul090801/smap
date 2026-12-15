// Package resolver applies smap's rule priority to registration declarations
// and builds a static mapping plan.
package resolver

import (
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strings"

	"github.com/janghanul090801/smap/analyzer"
	"github.com/janghanul090801/smap/diagnostics"
	"github.com/janghanul090801/smap/parser"
)

// ConversionKind identifies how a value is converted.
type ConversionKind int

const (
	// ConversionDirect assigns the value without a function call.
	ConversionDirect ConversionKind = iota
	// ConversionConverter calls a registered converter or resolver.
	ConversionConverter
	// ConversionHelper calls a generated helper function.
	ConversionHelper
	// ConversionDispatch calls the runtime Map dispatcher for the destination
	// type. It is used by explicit source paths to reuse nested mappings.
	ConversionDispatch
)

// Conversion describes a single value conversion.
type Conversion struct {
	Kind        ConversionKind
	Source      types.Type
	Destination types.Type
	Converter   *parser.FuncRef
	Helper      *Helper
}

// HelperKind identifies the generated helper body shape.
type HelperKind int

const (
	// HelperStruct builds a destination struct.
	HelperStruct HelperKind = iota
	// HelperSlice maps each slice element.
	HelperSlice
	// HelperArray maps each array element.
	HelperArray
	// HelperMap maps map keys and values.
	HelperMap
	// HelperPointer maps a pointer element.
	HelperPointer
	// HelperValueToPointer maps a value into a newly allocated pointer.
	HelperValueToPointer
)

// Helper is one generated mapping function.
type Helper struct {
	Name        string
	Kind        HelperKind
	Source      types.Type
	Destination types.Type
	SourcePtr   bool
	DestPtr     bool
	Fields      []FieldPlan
	Element     *Conversion
	MapKey      *Conversion
	MapValue    *Conversion
}

// FieldPlan is one destination struct field assignment.
type FieldPlan struct {
	Name string
	// SourceExpr is the expression passed to the field conversion.
	SourceExpr string
	// Guards are nil checks that must run before SourceExpr is evaluated.
	Guards     []PathGuard
	Conversion Conversion
}

// Dispatcher dispatches an unknown source value to a destination type.
type Dispatcher struct {
	Name        string
	Destination types.Type
	Cases       []DispatchCase
}

// DispatchCase maps one concrete source type.
type DispatchCase struct {
	Source     types.Type
	Conversion Conversion
}

// Plan is the complete generated mapping plan.
type Plan struct {
	Helpers     []*Helper
	Dispatchers []*Dispatcher
}

// Build converts registration declarations into a mapping plan.
func Build(pkg *types.Package, decls []parser.Declaration, diag *diagnostics.List) *Plan {
	b := &builder{
		pkg:       pkg,
		path:      pkg.Path(),
		whole:     make(map[string]*registeredConverter),
		fields:    make(map[string]map[string]*fieldRule),
		types:     make(map[string]*registeredConverter),
		pairs:     make(map[string]*pairSpec),
		helpers:   make(map[string]*Helper),
		usedNames: make(map[string]bool),
		scope:     pkg.Scope(),
		diag:      diag,
	}

	b.collect(decls)
	b.preparePathPairs()
	return b.plan()
}

type registeredConverter struct {
	ref *parser.FuncRef
	pos token.Position
}

// fieldRule is either a registered field resolver or an explicit source path.
type fieldRule struct {
	converter *parser.FuncRef
	path      *pathRule
	pos       token.Position
}

// PathGuard is a nil check emitted before a source path is evaluated.
type PathGuard struct {
	// Expr is the pointer expression to check, for example "src.Meta.Owner".
	Expr string
	// Path is the user-facing path prefix, for example "Meta.Owner".
	Path string
}

// pathRule is a resolved dot-separated source path.
type pathRule struct {
	expr        string
	source      types.Type
	destination types.Type
	guards      []PathGuard
	pos         token.Position
}

type pairSpec struct {
	source      types.Type
	destination types.Type
	pos         token.Position
}

type builder struct {
	pkg       *types.Package
	path      string
	whole     map[string]*registeredConverter
	fields    map[string]map[string]*fieldRule
	types     map[string]*registeredConverter
	pairs     map[string]*pairSpec
	paths     []*pathRule
	helpers   map[string]*Helper
	usedNames map[string]bool
	scope     *types.Scope
	diag      *diagnostics.List
}

func (b *builder) collect(decls []parser.Declaration) {
	for _, decl := range decls {
		if decl.Source == nil || decl.Destination == nil {
			continue
		}
		if analyzer.ContainsTypeParam(decl.Source) || analyzer.ContainsTypeParam(decl.Destination) {
			b.diag.Add(decl.Pos, "smap.%s uses a type parameter; source and destination must be concrete types", decl.Kind)
			continue
		}
		if !analyzer.TypeAccessible(decl.Source, b.path) {
			b.diag.Add(decl.Pos, "source type %s cannot be referenced from package %s because it contains unexported identifiers", analyzer.DisplayName(decl.Source), b.path)
			continue
		}
		if !analyzer.TypeAccessible(decl.Destination, b.path) {
			b.diag.Add(decl.Pos, "destination type %s cannot be referenced from package %s because it contains unexported identifiers", analyzer.DisplayName(decl.Destination), b.path)
			continue
		}

		switch decl.Kind {
		case parser.KindRegister:
			b.addWhole(decl)
		case parser.KindField:
			b.addField(decl)
		case parser.KindFieldPath:
			b.addFieldPath(decl)
		case parser.KindType:
			b.addType(decl)
		case parser.KindMap:
			b.addPair(decl.Source, decl.Destination, decl.Pos)
		}
	}
}

func (b *builder) addWhole(decl parser.Declaration) {
	key := pairKey(decl.Source, decl.Destination)
	if prev, ok := b.whole[key]; ok {
		b.diag.Add(decl.Pos, "duplicate whole-struct converter for %s -> %s (first declared at %s)", analyzer.DisplayName(decl.Source), analyzer.DisplayName(decl.Destination), formatPos(prev.pos))
		return
	}
	if !b.validateConverter(decl, decl.Source, decl.Destination, "whole-struct converter") {
		return
	}
	b.whole[key] = &registeredConverter{ref: decl.Func, pos: decl.Pos}
	b.addPair(decl.Source, decl.Destination, decl.Pos)
}

func (b *builder) addField(decl parser.Declaration) {
	field, ok := b.destinationField(decl, "RegisterField")
	if !ok {
		return
	}
	if decl.Func == nil || decl.Func.Sig == nil {
		b.diag.Add(decl.Pos, "resolver for field %s has no function signature", decl.Field)
		return
	}
	if !analyzer.ResolverSignature(decl.Func.Sig, decl.Source, field.Type()) {
		b.diag.Add(decl.Pos, "resolver for field %s must have the shape func(%s) %s", decl.Field, analyzer.DisplayName(decl.Source), analyzer.DisplayName(field.Type()))
		return
	}
	b.addFieldRule(decl, &fieldRule{converter: decl.Func, pos: decl.Pos}, "resolver")
}

func (b *builder) addFieldPath(decl parser.Declaration) {
	field, ok := b.destinationField(decl, "RegisterFieldPath")
	if !ok {
		return
	}
	expr, sourceType, guards, ok := b.resolvePath(decl.Source, decl.SourcePath, decl.Pos)
	if !ok {
		return
	}
	path := &pathRule{expr: expr, source: sourceType, destination: field.Type(), guards: guards, pos: decl.Pos}
	b.paths = append(b.paths, path)
	b.addFieldRule(decl, &fieldRule{path: path, pos: decl.Pos}, "source path")
}

// destinationField validates the source, destination, and destination field
// shared by RegisterField and RegisterFieldPath declarations.
func (b *builder) destinationField(decl parser.Declaration, call string) (*types.Var, bool) {
	if _, ok := analyzer.StructOf(analyzer.Deref(decl.Source)); !ok {
		b.diag.Add(decl.Pos, "smap.%s source %s is not a struct or pointer to struct", call, analyzer.DisplayName(decl.Source))
		return nil, false
	}
	dstStruct, ok := analyzer.StructOf(analyzer.Deref(decl.Destination))
	if !ok {
		b.diag.Add(decl.Pos, "smap.%s destination %s is not a struct or pointer to struct", call, analyzer.DisplayName(decl.Destination))
		return nil, false
	}
	field, ok := analyzer.FindField(dstStruct, decl.Field)
	if !ok {
		b.diag.Add(decl.Pos, "destination %s has no field %q", analyzer.DisplayName(decl.Destination), decl.Field)
		return nil, false
	}
	if field.Name() == "_" {
		b.diag.Add(decl.Pos, "cannot register a rule for blank field %q", decl.Field)
		return nil, false
	}
	if !analyzer.Accessible(field, b.path) {
		b.diag.Add(decl.Pos, "destination field %s.%s is not accessible from package %s", analyzer.DisplayName(decl.Destination), decl.Field, b.path)
		return nil, false
	}
	return field, true
}

func (b *builder) addFieldRule(decl parser.Declaration, rule *fieldRule, what string) {
	key := pairKey(decl.Source, decl.Destination)
	rules := b.fields[key]
	if rules == nil {
		rules = make(map[string]*fieldRule)
		b.fields[key] = rules
	}
	if prev, ok := rules[decl.Field]; ok {
		prevKind := "resolver"
		if prev.path != nil {
			prevKind = "source path"
		}
		if prevKind == what {
			b.diag.Add(decl.Pos, "duplicate %s for %s field %s (first declared at %s)", what, analyzer.DisplayName(decl.Destination), decl.Field, formatPos(prev.pos))
		} else {
			b.diag.Add(decl.Pos, "destination field %s.%s already has a %s rule (declared at %s)", analyzer.DisplayName(decl.Destination), decl.Field, prevKind, formatPos(prev.pos))
		}
		return
	}
	rules[decl.Field] = rule
	b.addPair(decl.Source, decl.Destination, decl.Pos)
}

// resolvePath validates a dot-separated source path and returns the generated
// expression, the type of its final value, and nil guards for pointer segments.
// The root and intermediate segments may be pointers, but intermediate pointers
// must point to structs. Generated code checks each intermediate pointer before
// dereferencing it.
func (b *builder) resolvePath(root types.Type, sourcePath string, pos token.Position) (string, types.Type, []PathGuard, bool) {
	if sourcePath == "" {
		b.diag.Add(pos, "smap.RegisterFieldPath source path is empty")
		return "", nil, nil, false
	}
	segments := strings.Split(sourcePath, ".")
	for _, segment := range segments {
		if !token.IsIdentifier(segment) {
			b.diag.Add(pos, "smap.RegisterFieldPath source path %q contains invalid field segment %q", sourcePath, segment)
			return "", nil, nil, false
		}
	}

	current := analyzer.Deref(root)
	if _, ok := analyzer.StructOf(current); !ok {
		b.diag.Add(pos, "smap.RegisterFieldPath source %s is not a struct or pointer to struct for source path %q", analyzer.DisplayName(root), sourcePath)
		return "", nil, nil, false
	}

	var guards []PathGuard
	var expr strings.Builder
	expr.WriteString("src")
	for i, segment := range segments {
		structType, _ := analyzer.StructOf(current)
		field, ok := analyzer.FindField(structType, segment)
		if !ok {
			b.diag.Add(pos, "source type %s has no field %q in path %q", analyzer.DisplayName(current), segment, sourcePath)
			return "", nil, nil, false
		}
		if !analyzer.Accessible(field, b.path) {
			b.diag.Add(pos, "source field %s.%s is not accessible from package %s", analyzer.DisplayName(current), segment, b.path)
			return "", nil, nil, false
		}
		expr.WriteString("." + segment)
		if i == len(segments)-1 {
			return expr.String(), field.Type(), guards, true
		}

		target := field.Type()
		if pointer, ok := analyzer.Pointer(target); ok {
			guards = append(guards, PathGuard{Expr: expr.String(), Path: strings.Join(segments[:i+1], ".")})
			target = pointer.Elem()
		}
		if _, ok := analyzer.StructOf(target); !ok {
			b.diag.Add(pos, "smap.RegisterFieldPath path %q traverses %s.%s, which is not a struct or pointer to struct; intermediate path segments must be struct or pointer-to-struct values", sourcePath, analyzer.DisplayName(current), segment)
			return "", nil, nil, false
		}
		current = target
	}
	return "", nil, nil, false
}

func (b *builder) addType(decl parser.Declaration) {
	key := pairKey(decl.Source, decl.Destination)
	if prev, ok := b.types[key]; ok {
		b.diag.Add(decl.Pos, "duplicate type converter for %s -> %s (first declared at %s)", analyzer.DisplayName(decl.Source), analyzer.DisplayName(decl.Destination), formatPos(prev.pos))
		return
	}
	if !b.validateConverter(decl, decl.Source, decl.Destination, "type converter") {
		return
	}
	b.types[key] = &registeredConverter{ref: decl.Func, pos: decl.Pos}
}

func (b *builder) validateConverter(decl parser.Declaration, source, destination types.Type, what string) bool {
	if decl.Func == nil || decl.Func.Sig == nil {
		b.diag.Add(decl.Pos, "%s for %s -> %s has no function signature", what, analyzer.DisplayName(source), analyzer.DisplayName(destination))
		return false
	}
	if !analyzer.ConverterSignature(decl.Func.Sig, source, destination) {
		b.diag.Add(decl.Pos, "%s for %s -> %s must have the shape func(%s) %s", what, analyzer.DisplayName(source), analyzer.DisplayName(destination), analyzer.DisplayName(source), analyzer.DisplayName(destination))
		return false
	}
	return true
}

func (b *builder) addPair(source, destination types.Type, pos token.Position) {
	key := pairKey(source, destination)
	if _, ok := b.pairs[key]; ok {
		return
	}
	b.pairs[key] = &pairSpec{source: source, destination: destination, pos: pos}
}

// preparePathPairs adds dispatcher pairs for source-path conversions that need
// a generated struct mapping. Direct assignments and registered converters stay
// static, and non-struct composites continue to use generated helpers. Struct
// conversions are delegated to the runtime Map dispatcher so nested mappings are
// reused recursively.
func (b *builder) preparePathPairs() {
	for _, path := range b.paths {
		if b.staticPathConversion(path.source, path.destination) {
			continue
		}
		if !containsStructMapping(path.source, path.destination) {
			continue
		}
		b.addPair(path.source, path.destination, path.pos)
	}
}

func (b *builder) staticPathConversion(source, destination types.Type) bool {
	if _, ok := b.whole[pairKey(source, destination)]; ok {
		return true
	}
	if analyzer.Assignable(source, destination) {
		return true
	}
	if _, ok := b.types[pairKey(source, destination)]; ok {
		return true
	}
	return false
}

// containsStructMapping reports whether a conversion needs a struct mapping,
// directly or through slice, array, map, or pointer elements.
func containsStructMapping(source, destination types.Type) bool {
	if structMappingPossible(source, destination) {
		return true
	}
	if srcSlice, ok := analyzer.Slice(source); ok {
		if dstSlice, ok := analyzer.Slice(destination); ok {
			return containsStructMapping(srcSlice.Elem(), dstSlice.Elem())
		}
	}
	if srcArray, ok := analyzer.Array(source); ok {
		if dstArray, ok := analyzer.Array(destination); ok && srcArray.Len() == dstArray.Len() {
			return containsStructMapping(srcArray.Elem(), dstArray.Elem())
		}
	}
	if srcMap, ok := analyzer.Map(source); ok {
		if dstMap, ok := analyzer.Map(destination); ok {
			return containsStructMapping(srcMap.Key(), dstMap.Key()) || containsStructMapping(srcMap.Elem(), dstMap.Elem())
		}
	}
	if srcPtr, ok := analyzer.Pointer(source); ok {
		if dstPtr, ok := analyzer.Pointer(destination); ok {
			return containsStructMapping(srcPtr.Elem(), dstPtr.Elem())
		}
	}
	return false
}

func (b *builder) plan() *Plan {
	pairKeys := make([]string, 0, len(b.pairs))
	for key := range b.pairs {
		pairKeys = append(pairKeys, key)
	}
	sort.Strings(pairKeys)

	dispatchers := make(map[string]*Dispatcher)
	var dispatchKeys []string

	for _, key := range pairKeys {
		pair := b.pairs[key]
		conv, ok := b.convert(pair.source, pair.destination)
		if !ok {
			b.diag.Add(pair.pos, "cannot generate a mapping from %s to %s; register a whole-struct converter or add a field resolver for the non-scalar types", analyzer.DisplayName(pair.source), analyzer.DisplayName(pair.destination))
			continue
		}

		dk := analyzer.Key(pair.destination)
		dispatcher := dispatchers[dk]
		if dispatcher == nil {
			dispatcher = &Dispatcher{
				Name:        b.uniqueName("smapDispatchTo" + analyzer.TypeLabel(pair.destination) + "_" + analyzer.HashString(dk)),
				Destination: pair.destination,
			}
			dispatchers[dk] = dispatcher
			dispatchKeys = append(dispatchKeys, dk)
		}
		dispatcher.Cases = append(dispatcher.Cases, DispatchCase{Source: pair.source, Conversion: conv})
	}

	slices.Sort(dispatchKeys)
	plan := &Plan{}
	for _, key := range dispatchKeys {
		d := dispatchers[key]
		sort.Slice(d.Cases, func(i, j int) bool {
			return analyzer.Key(d.Cases[i].Source) < analyzer.Key(d.Cases[j].Source)
		})
		plan.Dispatchers = append(plan.Dispatchers, d)
	}

	helperKeys := make([]string, 0, len(b.helpers))
	for key := range b.helpers {
		helperKeys = append(helperKeys, key)
	}
	sort.Slice(helperKeys, func(i, j int) bool {
		return b.helpers[helperKeys[i]].Name < b.helpers[helperKeys[j]].Name
	})
	for _, key := range helperKeys {
		plan.Helpers = append(plan.Helpers, b.helpers[key])
	}
	return plan
}

func (b *builder) convert(source, destination types.Type) (Conversion, bool) {
	// 1. Whole-struct converter.
	if c, ok := b.whole[pairKey(source, destination)]; ok {
		return Conversion{Kind: ConversionConverter, Source: source, Destination: destination, Converter: c.ref}, true
	}
	// 2. Direct assignment.
	if analyzer.Assignable(source, destination) {
		return Conversion{Kind: ConversionDirect, Source: source, Destination: destination}, true
	}
	// 3. Registered type converter.
	if c, ok := b.types[pairKey(source, destination)]; ok {
		return Conversion{Kind: ConversionConverter, Source: source, Destination: destination, Converter: c.ref}, true
	}
	// 4. Struct mapping.
	if structMappingPossible(source, destination) {
		if h, ok := b.helper(source, destination); ok {
			return Conversion{Kind: ConversionHelper, Source: source, Destination: destination, Helper: h}, true
		}
	}
	// 5. Slice, array, map, and non-struct pointer mapping.
	if h, ok := b.helper(source, destination); ok {
		return Conversion{Kind: ConversionHelper, Source: source, Destination: destination, Helper: h}, true
	}
	return Conversion{}, false
}

func structMappingPossible(source, destination types.Type) bool {
	_, sourceOK := analyzer.StructOf(analyzer.Deref(source))
	_, destOK := analyzer.StructOf(analyzer.Deref(destination))
	return sourceOK && destOK
}

func (b *builder) helper(source, destination types.Type) (*Helper, bool) {
	if !analyzer.TypeAccessible(source, b.path) || !analyzer.TypeAccessible(destination, b.path) {
		return nil, false
	}
	key := pairKey(source, destination)
	if h, ok := b.helpers[key]; ok {
		return h, true
	}

	h := &Helper{
		Name:        b.uniqueName("smapMap" + analyzer.TypeLabel(source) + "To" + analyzer.TypeLabel(destination) + "_" + analyzer.HashString(key)),
		Source:      source,
		Destination: destination,
	}
	b.helpers[key] = h

	ok := b.buildHelper(h)
	if !ok {
		delete(b.helpers, key)
		return nil, false
	}
	return h, true
}

func (b *builder) buildHelper(h *Helper) bool {
	sourcePtr, sp := analyzer.Pointer(h.Source)
	destPtr, dp := analyzer.Pointer(h.Destination)
	h.SourcePtr = sp
	h.DestPtr = dp

	// Struct or pointer-to-struct mapping.
	if srcStruct, ok := analyzer.StructOf(analyzer.Deref(h.Source)); ok {
		if dstStruct, ok := analyzer.StructOf(analyzer.Deref(h.Destination)); ok {
			h.Kind = HelperStruct
			h.Fields = b.buildFields(h.Source, h.Destination, srcStruct, dstStruct)
			return true
		}
	}

	switch {
	case sp && dp:
		h.Kind = HelperPointer
		elem, ok := b.convert(sourcePtr.Elem(), destPtr.Elem())
		if !ok {
			return false
		}
		h.Element = &elem
		return true

	case !sp && dp:
		h.Kind = HelperValueToPointer
		elem, ok := b.convert(h.Source, destPtr.Elem())
		if !ok {
			return false
		}
		h.Element = &elem
		return true

	case sp && !dp:
		// Pointer to non-struct value is unsupported without an explicit
		// converter because no nil policy can be inferred.
		return false
	}

	if srcSlice, ok := analyzer.Slice(h.Source); ok {
		dstSlice, ok := analyzer.Slice(h.Destination)
		if !ok {
			return false
		}
		h.Kind = HelperSlice
		elem, ok := b.convert(srcSlice.Elem(), dstSlice.Elem())
		if !ok {
			return false
		}
		h.Element = &elem
		return true
	}

	if srcArray, ok := analyzer.Array(h.Source); ok {
		dstArray, ok := analyzer.Array(h.Destination)
		if !ok || srcArray.Len() != dstArray.Len() {
			return false
		}
		h.Kind = HelperArray
		elem, ok := b.convert(srcArray.Elem(), dstArray.Elem())
		if !ok {
			return false
		}
		h.Element = &elem
		return true
	}

	if srcMap, ok := analyzer.Map(h.Source); ok {
		dstMap, ok := analyzer.Map(h.Destination)
		if !ok {
			return false
		}
		keyConv, ok := b.convert(srcMap.Key(), dstMap.Key())
		if !ok {
			return false
		}
		valueConv, ok := b.convert(srcMap.Elem(), dstMap.Elem())
		if !ok {
			return false
		}
		h.Kind = HelperMap
		h.MapKey = &keyConv
		h.MapValue = &valueConv
		return true
	}

	return false
}

func (b *builder) buildFields(source, destination types.Type, srcStruct, dstStruct *types.Struct) []FieldPlan {
	key := pairKey(source, destination)
	rules := b.fields[key]

	var fields []FieldPlan
	for field := range dstStruct.Fields() {
		field := field
		if field.Name() == "_" || !analyzer.Accessible(field, b.path) {
			continue
		}

		if rule := rules[field.Name()]; rule != nil {
			switch {
			case rule.converter != nil:
				fields = append(fields, FieldPlan{
					Name:       field.Name(),
					SourceExpr: "src",
					Conversion: Conversion{
						Kind:        ConversionConverter,
						Source:      source,
						Destination: field.Type(),
						Converter:   rule.converter,
					},
				})
			case rule.path != nil:
				conv, ok := b.pathConversion(rule.path)
				if !ok {
					b.diag.Add(rule.pos, "cannot map destination field %s.%s from source path %q: %s cannot be converted to %s", analyzer.DisplayName(destination), field.Name(), rule.path.expr, analyzer.DisplayName(rule.path.source), analyzer.DisplayName(field.Type()))
					continue
				}
				fields = append(fields, FieldPlan{Name: field.Name(), SourceExpr: rule.path.expr, Guards: rule.path.guards, Conversion: conv})
			}
			continue
		}

		srcField, ok := analyzer.FindSourceField(srcStruct, field.Name(), b.path)
		if ok {
			conv, ok := b.convert(srcField.Type(), field.Type())
			if !ok {
				continue
			}
			fields = append(fields, FieldPlan{Name: field.Name(), SourceExpr: "src." + field.Name(), Conversion: conv})
			continue
		}
	}
	return fields
}

func (b *builder) pathConversion(path *pathRule) (Conversion, bool) {
	if b.staticPathConversion(path.source, path.destination) {
		return b.convert(path.source, path.destination)
	}
	if containsStructMapping(path.source, path.destination) {
		return Conversion{
			Kind:        ConversionDispatch,
			Source:      path.source,
			Destination: path.destination,
		}, true
	}
	return b.convert(path.source, path.destination)
}

func (b *builder) uniqueName(base string) string {
	name := base
	for i := 2; ; i++ {
		if b.usedNames[name] {
			name = base + "_" + itoa(i)
			continue
		}
		if b.scope != nil && b.scope.Lookup(name) != nil {
			b.usedNames[name] = true
			name = base + "_" + itoa(i)
			continue
		}
		b.usedNames[name] = true
		return name
	}
}
