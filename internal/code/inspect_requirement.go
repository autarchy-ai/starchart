package code

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

const (
	assignmentUse   = "assignment"
	argumentUse     = "argument"
	returnUse       = "return"
	conversionUse   = "conversion"
	typeArgumentUse = "type-argument"
)

// requirement is a source site that needs one type to satisfy another.
type requirement struct {
	destination, source types.Type
	use                 string
	pos                 token.Pos
}

// requirements gives the sites of one syntax node, without the sites of its
// children. A destination or a source is nil where the syntax has no type.
func requirements(info *types.Info, node ast.Node) []requirement {
	switch n := node.(type) {
	case *ast.AssignStmt:
		if n.Tok == token.ASSIGN || n.Tok == token.DEFINE {
			return valueRequirements(info, typesOf(info, n.Lhs), n.Rhs, assignmentUse)
		}
	case *ast.ValueSpec:
		if n.Type != nil {
			return valueRequirements(info, slices.Repeat([]types.Type{info.TypeOf(n.Type)}, len(n.Names)), n.Values, assignmentUse)
		}
	case *ast.SendStmt:
		if channel, ok := underlying(info.TypeOf(n.Chan)).(*types.Chan); ok {
			return valueRequirements(info, []types.Type{channel.Elem()}, []ast.Expr{n.Value}, assignmentUse)
		}
	case *ast.RangeStmt:
		return rangeRequirements(info, n)
	case *ast.CompositeLit:
		return literalRequirements(info, n)
	case *ast.CallExpr:
		return callRequirements(info, n)
	case *ast.Ident:
		return constraintRequirements(info, n)
	case *ast.FuncDecl:
		if fn, ok := info.Defs[n.Name].(*types.Func); ok && n.Body != nil {
			return returnRequirements(info, fn.Signature(), n.Body)
		}
	case *ast.FuncLit:
		if signature, ok := info.TypeOf(n).(*types.Signature); ok {
			return returnRequirements(info, signature, n.Body)
		}
	}
	return nil
}

// constraintRequirements pairs each constraint of a generic function or type
// with its explicit or inferred type argument.
func constraintRequirements(info *types.Info, n *ast.Ident) []requirement {
	instance, ok := info.Instances[n]
	if !ok {
		return nil
	}
	generic, ok := info.Uses[n].Type().(interface{ TypeParams() *types.TypeParamList })
	if !ok {
		return nil
	}
	parameters := generic.TypeParams()
	arguments := slices.Collect(instance.TypeArgs.Types())
	var list []requirement
	for i := range min(parameters.Len(), len(arguments)) {
		constraint := substitute(parameters.At(i).Constraint(), parameters, arguments)
		list = append(list, requirement{constraint, arguments[i], typeArgumentUse, n.Pos()})
	}
	return list
}

func underlying(typ types.Type) types.Type {
	if typ == nil {
		return nil
	}
	return typ.Underlying()
}

func typesOf(info *types.Info, exprs []ast.Expr) []types.Type {
	list := make([]types.Type, 0, len(exprs))
	for _, expr := range exprs {
		list = append(list, info.TypeOf(expr))
	}
	return list
}

func tupleTypes(tuple *types.Tuple) []types.Type {
	list := make([]types.Type, 0, tuple.Len())
	for v := range tuple.Variables() {
		list = append(list, v.Type())
	}
	return list
}

// valueRequirements pairs each destination with its value. One expression can
// supply all values, from a call or from a form with a second boolean result.
func valueRequirements(info *types.Info, destinations []types.Type, values []ast.Expr, use string) []requirement {
	sources := typesOf(info, values)
	if len(values) == 1 {
		if tuple, ok := sources[0].(*types.Tuple); ok {
			sources = tupleTypes(tuple)
		}
	}
	var list []requirement
	for i, destination := range destinations[:min(len(destinations), len(sources))] {
		list = append(list, requirement{destination, sources[i], use, values[min(i, len(values)-1)].Pos()})
	}
	return list
}

func rangeRequirements(info *types.Info, n *ast.RangeStmt) []requirement {
	if n.Tok != token.ASSIGN {
		return nil
	}
	var list []requirement
	sources := rangeTypes(info.TypeOf(n.X))
	for i, expr := range []ast.Expr{n.Key, n.Value} {
		if expr != nil && i < len(sources) {
			list = append(list, requirement{info.TypeOf(expr), sources[i], assignmentUse, n.X.Pos()})
		}
	}
	return list
}

// rangeTypes gives the types of the iteration values. It gives none for a
// type parameter.
func rangeTypes(operand types.Type) []types.Type {
	index := types.Typ[types.Int]
	switch typ := underlying(operand).(type) {
	case *types.Basic:
		if typ.Info()&types.IsString != 0 {
			return []types.Type{index, types.Universe.Lookup("rune").Type()}
		}
		return []types.Type{operand}
	case *types.Slice:
		return []types.Type{index, typ.Elem()}
	case *types.Array:
		return []types.Type{index, typ.Elem()}
	case *types.Pointer:
		if array, ok := typ.Elem().Underlying().(*types.Array); ok {
			return []types.Type{index, array.Elem()}
		}
	case *types.Map:
		return []types.Type{typ.Key(), typ.Elem()}
	case *types.Chan:
		return []types.Type{typ.Elem()}
	case *types.Signature:
		if yield, ok := typ.Params().At(0).Type().Underlying().(*types.Signature); ok {
			return tupleTypes(yield.Params())
		}
	}
	return nil
}

func literalRequirements(info *types.Info, n *ast.CompositeLit) []requirement {
	typ := underlying(info.TypeOf(n))
	// An element of a literal can omit the address operator and its type.
	if pointer, ok := typ.(*types.Pointer); ok {
		typ = pointer.Elem().Underlying()
	}
	var list []requirement
	add := func(destination types.Type, value ast.Expr) {
		list = append(list, requirement{destination, info.TypeOf(value), assignmentUse, value.Pos()})
	}
	for i, element := range n.Elts {
		var key ast.Expr
		value := element
		if pair, ok := element.(*ast.KeyValueExpr); ok {
			key, value = pair.Key, pair.Value
		}
		switch typ := typ.(type) {
		case *types.Struct:
			add(fieldType(info, typ, key, i), value)
		case *types.Map:
			add(typ.Key(), key)
			add(typ.Elem(), value)
		case interface{ Elem() types.Type }:
			add(typ.Elem(), value)
		}
	}
	return list
}

func fieldType(info *types.Info, typ *types.Struct, key ast.Expr, index int) types.Type {
	if name, ok := key.(*ast.Ident); ok {
		return info.TypeOf(name)
	}
	return typ.Field(index).Type()
}

func callRequirements(info *types.Info, n *ast.CallExpr) []requirement {
	typ := info.TypeOf(n.Fun)
	if info.Types[n.Fun].IsType() {
		return valueRequirements(info, []types.Type{typ}, n.Args, conversionUse)
	}
	signature, ok := underlying(typ).(*types.Signature)
	if !ok {
		return nil
	}
	parameters := tupleTypes(signature.Params())
	if signature.Variadic() && !n.Ellipsis.IsValid() {
		parameters = variadicTypes(parameters, argumentCount(info, n.Args))
	}
	return valueRequirements(info, parameters, n.Args, argumentUse)
}

// argumentCount counts the values, because one call can supply all arguments.
func argumentCount(info *types.Info, args []ast.Expr) int {
	if len(args) == 1 {
		if tuple, ok := info.TypeOf(args[0]).(*types.Tuple); ok {
			return tuple.Len()
		}
	}
	return len(args)
}

// variadicTypes replaces the last parameter with one element type for each of
// its arguments.
func variadicTypes(parameters []types.Type, count int) []types.Type {
	last := len(parameters) - 1
	slice, ok := parameters[last].Underlying().(*types.Slice)
	if !ok {
		return parameters
	}
	return append(parameters[:last], slices.Repeat([]types.Type{slice.Elem()}, max(0, count-last))...)
}

// returnRequirements reads the return statements of one function. A nested
// function literal has its own results.
func returnRequirements(info *types.Info, signature *types.Signature, body *ast.BlockStmt) []requirement {
	results := tupleTypes(signature.Results())
	var list []requirement
	ast.Inspect(body, func(n ast.Node) bool {
		if statement, ok := n.(*ast.ReturnStmt); ok {
			list = append(list, valueRequirements(info, results, statement.Results, returnUse)...)
		}
		_, nested := n.(*ast.FuncLit)
		return !nested
	})
	return list
}
