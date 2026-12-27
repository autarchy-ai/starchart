package code

import (
	"go/types"
	"slices"
	"strconv"
	"strings"
)

// renderAPI returns the exported API of a package: the package name and then
// one line for each exported declaration, method and promoted field, in byte
// order. Private types of the package have lines only when a line of the
// interface uses them.
func renderAPI(pkg *types.Package) []string {
	r := apiRenderer{pkg: pkg, seen: make(map[*types.TypeName]bool)}
	for _, name := range pkg.Scope().Names() {
		if obj := pkg.Scope().Lookup(name); obj.Exported() {
			r.addObject(obj)
		}
	}
	for len(r.pending) > 0 {
		obj := r.pending[0]
		r.pending = r.pending[1:]
		r.addType(obj)
	}
	slices.Sort(r.lines)
	return append([]string{"name " + pkg.Name()}, r.lines...)
}

// apiRenderer collects the lines of one package.
type apiRenderer struct {
	pkg   *types.Package
	lines []string
	// seen are the private types that a line uses, and pending are those
	// that have no lines yet.
	seen    map[*types.TypeName]bool
	pending []*types.TypeName
}

func (r *apiRenderer) add(parts ...string) {
	r.lines = append(r.lines, strings.Join(parts, ""))
}

func (r *apiRenderer) addObject(obj types.Object) {
	switch obj := obj.(type) {
	case *types.Const:
		r.add("const ", obj.Name(), " ", r.text(obj.Type()), " = ", obj.Val().ExactString())
	case *types.Var:
		r.add("var ", obj.Name(), " ", r.text(obj.Type()))
	case *types.Func:
		r.add("func ", obj.Name(), r.signature(obj.Signature()))
	case *types.TypeName:
		r.addType(obj)
	}
}

func (r *apiRenderer) addType(obj *types.TypeName) {
	switch t := obj.Type().(type) {
	case *types.Alias:
		r.add("type ", obj.Name(), r.typeParams(t.TypeParams()), " = ", r.text(t.Rhs()))
	case *types.Named:
		underlying := t.Underlying()
		s, isStruct := underlying.(*types.Struct)
		if isStruct {
			underlying = r.cleanStruct(s, false)
		}
		r.add("type ", obj.Name(), r.typeParams(t.TypeParams()), " ", r.text(underlying))
		if !types.IsInterface(t) {
			r.addMembers(obj.Name(), t, isStruct)
		}
	}
}

// addMembers adds the exported methods of the type and of its pointer, and
// the exported fields that the embedded fields of a struct supply.
func (r *apiRenderer) addMembers(name string, t *types.Named, isStruct bool) {
	var self types.Type = t
	if params := t.TypeParams(); params.Len() > 0 {
		// Methods then use the parameter names of the type declaration.
		args, names := make([]types.Type, 0, params.Len()), make([]string, 0, params.Len())
		for p := range params.TypeParams() {
			args, names = append(args, p), append(names, p.Obj().Name())
		}
		self = instantiate(t, args)
		name += "[" + strings.Join(names, ", ") + "]"
	}
	values := types.NewMethodSet(self)
	for method := range types.NewMethodSet(types.NewPointer(self)).Methods() {
		sig, ok := method.Type().(*types.Signature)
		if !ok || !method.Obj().Exported() {
			continue
		}
		receiver := name
		if values.Lookup(method.Obj().Pkg(), method.Obj().Name()) == nil {
			receiver = "*" + name
		}
		r.add("method (", receiver, ") ", method.Obj().Name(), r.signature(sig))
	}
	if !isStruct {
		return
	}
	for _, field := range promotedNames(self) {
		// The lookup applies the depth and ambiguity rules of Go.
		obj, index, _ := types.LookupFieldOrMethod(self, true, r.pkg, field)
		if v, ok := obj.(*types.Var); ok && len(index) > 1 {
			r.add("field ", name, ".", field, " ", r.text(v.Type()), fieldTag(self, index))
		}
	}
}

// promotedNames returns the names of the exported fields of all structs that
// t embeds, directly or through other embedded types.
func promotedNames(t types.Type) []string {
	var names []string
	seen := make(map[any]bool)
	for pending := []types.Type{t}; len(pending) > 0; pending = pending[1:] {
		key, s := embeddedStruct(pending[0])
		if s == nil || seen[key] {
			continue
		}
		seen[key] = true
		for f := range s.Fields() {
			if f.Exported() {
				names = append(names, f.Name())
			}
			if f.Embedded() {
				pending = append(pending, f.Type())
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// fieldTag formats the tag of the field that index selects through embedded
// fields, as in a struct type. It returns no text for an empty tag.
func fieldTag(t types.Type, index []int) string {
	tag := ""
	for _, i := range index {
		_, s := embeddedStruct(t)
		t, tag = s.Field(i).Type(), s.Tag(i)
	}
	if tag == "" {
		return ""
	}
	return " " + strconv.Quote(tag)
}

// embeddedStruct returns the struct of a type or its pointer, with a key for
// its declaration. All instances of a generic type have the same key. It
// returns no struct for each other type.
func embeddedStruct(t types.Type) (key any, s *types.Struct) {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	s, ok := t.Underlying().(*types.Struct)
	if !ok {
		return nil, nil
	}
	if named, ok := types.Unalias(t).(*types.Named); ok {
		return named.Obj(), s
	}
	return s, s
}

// text formats the public part of a type. A type of another package has its
// full import path.
func (r *apiRenderer) text(t types.Type) string {
	return types.TypeString(r.clean(t), types.RelativeTo(r.pkg))
}

// signature formats the type parameters, the parameters and the results.
func (r *apiRenderer) signature(sig *types.Signature) string {
	return r.typeParams(sig.TypeParams()) + strings.TrimPrefix(r.text(sig), "func")
}

func (r *apiRenderer) typeParams(params *types.TypeParamList) string {
	if params.Len() == 0 {
		return ""
	}
	parts := make([]string, 0, params.Len())
	for p := range params.TypeParams() {
		parts = append(parts, p.Obj().Name()+" "+r.text(p.Constraint()))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// clean returns the type without its private parts and records the private
// types of the package that it uses. It does not go into a named type, so
// each call stops.
func (r *apiRenderer) clean(t types.Type) types.Type {
	switch t := t.(type) {
	case *types.Alias:
		if obj := t.Obj(); obj.Pkg() != nil && !obj.Exported() {
			// The alias is only a private name for a type.
			return r.clean(types.Unalias(t))
		}
		return r.cleanArguments(t, t.TypeArgs())
	case *types.Named:
		r.use(t.Obj())
		return r.cleanArguments(t, t.TypeArgs())
	case *types.Pointer:
		return types.NewPointer(r.clean(t.Elem()))
	case *types.Slice:
		return types.NewSlice(r.clean(t.Elem()))
	case *types.Array:
		return types.NewArray(r.clean(t.Elem()), t.Len())
	case *types.Chan:
		return types.NewChan(t.Dir(), r.clean(t.Elem()))
	case *types.Map:
		return types.NewMap(r.clean(t.Key()), r.clean(t.Elem()))
	case *types.Signature:
		return types.NewSignatureType(nil, nil, nil, r.cleanTuple(t.Params()), r.cleanTuple(t.Results()), t.Variadic())
	case *types.Struct:
		return r.cleanStruct(t, true)
	case *types.Interface:
		return r.cleanInterface(t)
	case *types.Union:
		terms := make([]*types.Term, 0, t.Len())
		for term := range t.Terms() {
			terms = append(terms, types.NewTerm(term.Tilde(), r.clean(term.Type())))
		}
		return types.NewUnion(terms)
	}
	return t
}

// use records a private type of the package.
func (r *apiRenderer) use(obj *types.TypeName) {
	if obj.Pkg() == r.pkg && !obj.Exported() && !r.seen[obj] {
		r.seen[obj] = true
		r.pending = append(r.pending, obj)
	}
}

// A genericType is a named type or an alias.
type genericType interface {
	types.Type
	Obj() *types.TypeName
}

func (r *apiRenderer) cleanArguments(t genericType, args *types.TypeList) types.Type {
	if args.Len() == 0 {
		return t
	}
	cleaned := make([]types.Type, 0, args.Len())
	for arg := range args.Types() {
		cleaned = append(cleaned, r.clean(arg))
	}
	return instantiate(t, cleaned)
}

// instantiate gives type arguments to the generic declaration of t. The
// arguments come from checked source, so it needs no second check.
func instantiate(t genericType, args []types.Type) types.Type {
	instance, err := types.Instantiate(nil, t.Obj().Type(), args, false)
	if err != nil {
		return t
	}
	return instance
}

func (r *apiRenderer) cleanTuple(tuple *types.Tuple) *types.Tuple {
	vars := make([]*types.Var, 0, tuple.Len())
	for v := range tuple.Variables() {
		vars = append(vars, types.NewParam(v.Pos(), v.Pkg(), v.Name(), r.clean(v.Type())))
	}
	return types.NewTuple(vars...)
}

// cleanStruct keeps the exported fields. A struct without a name has no field
// and method lines, so it also keeps the private types that it embeds.
func (r *apiRenderer) cleanStruct(s *types.Struct, embedded bool) *types.Struct {
	var fields []*types.Var
	var tags []string
	for i := range s.NumFields() {
		f := s.Field(i)
		if f.Exported() || embedded && f.Embedded() {
			fields = append(fields, types.NewField(f.Pos(), f.Pkg(), f.Name(), r.clean(f.Type()), f.Embedded()))
			tags = append(tags, s.Tag(i))
		}
	}
	return types.NewStruct(fields, tags)
}

// cleanInterface returns one flat interface. It has the exported methods, also
// of embedded interfaces, and the type constraints. The method "_" stands for
// all private methods, because only this package can implement them.
func (r *apiRenderer) cleanInterface(t *types.Interface) *types.Interface {
	var methods []*types.Func
	private := false
	for m := range t.Methods() {
		if !m.Exported() {
			private = true
			continue
		}
		if sig, ok := r.clean(m.Type()).(*types.Signature); ok {
			methods = append(methods, types.NewFunc(m.Pos(), m.Pkg(), m.Name(), sig))
		}
	}
	if private {
		methods = append(methods, types.NewFunc(0, r.pkg, "_", types.NewSignatureType(nil, nil, nil, nil, nil, false)))
	}
	flat := types.NewInterfaceType(methods, r.constraints(t)).Complete()
	if t.IsImplicit() {
		flat.MarkImplicit()
	}
	return flat
}

// constraints returns the type constraints of an interface and of the
// interfaces that it embeds.
func (r *apiRenderer) constraints(t *types.Interface) []types.Type {
	var result []types.Type
	for e := range t.EmbeddedTypes() {
		embedded, ok := e.Underlying().(*types.Interface)
		switch {
		case !ok, types.Identical(e, types.Universe.Lookup("comparable").Type()):
			result = append(result, r.clean(e))
		default:
			result = append(result, r.constraints(embedded)...)
		}
	}
	return result
}
