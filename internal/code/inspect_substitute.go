package code

import (
	"go/types"
	"iter"
)

// substitute replaces the type parameters of a generic declaration with the
// type arguments of an instance. go/types gives this operation only for a
// complete declaration, and not for a constraint or the source of a definition.
func substitute(typ types.Type, parameters *types.TypeParamList, arguments []types.Type) types.Type {
	for i, argument := range arguments {
		if parameters.At(i) == types.Unalias(typ) {
			return argument
		}
	}
	return applyParts(typ, func(typ types.Type) types.Type { return substitute(typ, parameters, arguments) })
}

// uniform gives identical types the same text. It uses the original type of an
// alias and the method set of an interface literal.
func uniform(typ types.Type) types.Type {
	typ = types.Unalias(typ)
	if basic, ok := typ.(*types.Basic); ok {
		return types.Typ[basic.Kind()]
	}
	iface, ok := typ.(*types.Interface)
	if !ok {
		return applyParts(typ, uniform)
	}
	if iface.Empty() {
		return types.Universe.Lookup("any").Type()
	}
	return types.NewInterfaceType(applyMethods(iface.Methods(), uniform), nil).Complete()
}

// canBeIdentical reports whether type arguments can make a type identical to a
// closed type. It does not examine the constraints of the type parameters.
func canBeIdentical(typ, closed types.Type) bool {
	arguments := map[*types.TypeParam]types.Type{}
	var match func(a, b types.Type) bool
	match = func(a, b types.Type) bool {
		if parameter, ok := a.(*types.TypeParam); ok {
			if arguments[parameter] == nil {
				arguments[parameter] = b
			}
			return types.Identical(arguments[parameter], b)
		}
		shapeA, partsA := shape(a)
		shapeB, partsB := shape(b)
		if !types.Identical(shapeA, shapeB) {
			return false
		}
		for i := range partsA {
			if !match(partsA[i], partsB[i]) {
				return false
			}
		}
		return true
	}
	return match(uniform(typ), uniform(closed))
}

// shape separates a type from the types that it contains. Identical shapes have
// the same number of parts.
func shape(typ types.Type) (types.Type, []types.Type) {
	var parts []types.Type
	outer := applyParts(typ, func(part types.Type) types.Type {
		parts = append(parts, part)
		return types.Typ[types.Int]
	})
	return outer, parts
}

// applyParts makes a type again with a change to each type that it contains.
func applyParts(typ types.Type, apply func(types.Type) types.Type) types.Type {
	switch typ := types.Unalias(typ).(type) {
	case *types.Named:
		return applyNamed(typ, apply)
	case *types.Pointer:
		return types.NewPointer(apply(typ.Elem()))
	case *types.Slice:
		return types.NewSlice(apply(typ.Elem()))
	case *types.Array:
		return types.NewArray(apply(typ.Elem()), typ.Len())
	case *types.Map:
		return types.NewMap(apply(typ.Key()), apply(typ.Elem()))
	case *types.Chan:
		return types.NewChan(typ.Dir(), apply(typ.Elem()))
	case *types.Signature:
		return applySignature(typ, apply)
	case *types.Struct:
		return applyStruct(typ, apply)
	case *types.Interface:
		return applyInterface(typ, apply)
	default:
		return typ
	}
}

func applyNamed(typ *types.Named, apply func(types.Type) types.Type) types.Type {
	if typ.TypeArgs().Len() == 0 {
		return typ
	}
	arguments := make([]types.Type, 0, typ.TypeArgs().Len())
	for argument := range typ.TypeArgs().Types() {
		arguments = append(arguments, apply(argument))
	}
	return instantiate(typ, arguments)
}

func applySignature(typ *types.Signature, apply func(types.Type) types.Type) *types.Signature {
	tuple := func(tuple *types.Tuple) *types.Tuple {
		list := make([]*types.Var, 0, tuple.Len())
		for v := range tuple.Variables() {
			part := v.Type()
			if slice, ok := part.(*types.Slice); ok {
				part = types.NewSlice(apply(slice.Elem())) // A variadic parameter must stay a slice.
			} else {
				part = apply(part)
			}
			list = append(list, types.NewParam(v.Pos(), v.Pkg(), "", part))
		}
		return types.NewTuple(list...)
	}
	return types.NewSignatureType(nil, nil, nil, tuple(typ.Params()), tuple(typ.Results()), typ.Variadic())
}

func applyStruct(typ *types.Struct, apply func(types.Type) types.Type) *types.Struct {
	var fields []*types.Var
	var tags []string
	for i := range typ.NumFields() {
		f := typ.Field(i)
		fields = append(fields, types.NewField(f.Pos(), f.Pkg(), f.Name(), apply(f.Type()), f.Embedded()))
		tags = append(tags, typ.Tag(i))
	}
	return types.NewStruct(fields, tags)
}

func applyInterface(typ *types.Interface, apply func(types.Type) types.Type) *types.Interface {
	var embedded []types.Type
	for e := range typ.EmbeddedTypes() {
		embedded = append(embedded, apply(e))
	}
	return types.NewInterfaceType(applyMethods(typ.ExplicitMethods(), apply), embedded).Complete()
}

func applyMethods(methods iter.Seq[*types.Func], apply func(types.Type) types.Type) []*types.Func {
	var list []*types.Func
	for m := range methods {
		list = append(list, types.NewFunc(m.Pos(), m.Pkg(), m.Name(), applySignature(m.Signature(), apply)))
	}
	return list
}
