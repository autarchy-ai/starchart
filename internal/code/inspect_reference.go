package code

import (
	"context"
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"
)

type referenceScanner struct {
	build    inspectionBuild
	pkg      *packages.Package
	identity InspectionIdentity
	// recorder gives the function that receives each use of an original object,
	// or nil to ignore it. The object is nil for a call of a function value.
	recorder func(types.Object) func(InspectionReference)
	calls    map[*ast.Ident]string
	// visit receives each syntax node before its children. Nil means no visit.
	visit func(ast.Node, InspectionFrom)
	// caller is the enclosing declaration, or nil in a package initializer.
	caller *types.Func
	err    error
}

func (b inspectionBuild) references(ctx context.Context, declarations []selectedDeclaration, r *SymbolInspection) error {
	targets := make(map[types.Object]int, len(declarations))
	for i, d := range declarations {
		targets[semanticOrigin(d.object)] = i
	}
	for _, entry := range b.entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		typed, err := b.scanReferences(ctx, entry, targets, r.Results)
		if err != nil {
			return err
		}
		if !typed {
			r.Gaps = append(r.Gaps, "syntax")
		}
	}
	return nil
}

// scanReferences appends the uses of the targets in one package variant to
// their results. It returns false when a file has no typed original syntax,
// and scans the other files.
func (b inspectionBuild) scanReferences(ctx context.Context, entry inspectedPackage, targets map[types.Object]int, results []InspectionSymbolResult) (bool, error) {
	scanner := newReferenceScanner(b, entry, func(obj types.Object) func(InspectionReference) {
		index, ok := targets[obj]
		if !ok {
			return nil
		}
		return func(ref InspectionReference) { results[index].References = append(results[index].References, ref) }
	})
	return scanner.scanFiles(ctx)
}

// scanFiles returns false when a file has no typed original syntax, and scans the other files.
func (s *referenceScanner) scanFiles(ctx context.Context) (bool, error) {
	complete := true
	for _, name := range s.pkg.GoFiles {
		typed, err := s.scanFile(ctx, name)
		if err != nil {
			return false, err
		}
		complete = complete && typed
	}
	return complete, nil
}

func newReferenceScanner(b inspectionBuild, entry inspectedPackage, recorder func(types.Object) func(InspectionReference)) *referenceScanner {
	identity := InspectionIdentity{Path: entry.report.Path, Variant: entry.report.Variant, ForTest: entry.report.ForTest}
	return &referenceScanner{build: b, pkg: entry.pkg, identity: identity, recorder: recorder}
}

// scanFile returns false when the file has no typed original syntax.
func (s *referenceScanner) scanFile(ctx context.Context, name string) (bool, error) {
	syntax, _, typed, err := inspectionSyntax(s.pkg, name)
	if err != nil || !typed {
		return false, err
	}
	s.calls = make(map[*ast.Ident]string)
	s.scan(ctx, syntax, InspectionFrom{Kind: "package"})
	return true, s.err
}

func (s *referenceScanner) scan(ctx context.Context, node ast.Node, from InspectionFrom) {
	ast.Inspect(node, func(n ast.Node) bool {
		if s.err != nil {
			return false
		}
		if s.err = ctx.Err(); s.err != nil {
			return false
		}
		if fn, ok := n.(*ast.FuncDecl); ok {
			s.scanFunction(ctx, fn)
			return false
		}
		if s.visit != nil && n != nil {
			s.visit(n, from)
		}
		switch n := n.(type) {
		case *ast.CallExpr:
			s.call(n)
			s.functionCall(n, from)
		case *ast.RangeStmt:
			s.functionRange(n, from)
		case *ast.SelectorExpr:
			s.selection(n)
		case *ast.Ident:
			if file, ok := node.(*ast.File); ok && n == file.Name {
				return true
			}
			s.identifier(n, from)
		}
		return true
	})
}

func (s *referenceScanner) scanFunction(ctx context.Context, fn *ast.FuncDecl) {
	obj, ok := s.pkg.TypesInfo.Defs[fn.Name].(*types.Func)
	if !ok {
		s.err = ErrInspectionIncomplete
		return
	}
	site, err := semanticSite(s.pkg, s.build.root, fn.Name.Pos())
	if err != nil {
		s.err = err
		return
	}
	s.caller = obj
	defer func() { s.caller = nil }()
	from := InspectionFrom{Kind: "func", Name: new(fn.Name.Name), Line: new(site.Line), Column: new(site.Column)}
	if receiver, ok := methodReceiver(obj).(*types.Named); ok {
		from.Kind = "method"
		from.Receiver = new(receiver.Obj().Name())
	}
	if s.visit != nil {
		s.visit(fn, from)
	}
	s.scan(ctx, fn.Type, from)
	if fn.Recv != nil {
		s.scan(ctx, fn.Recv, from)
	}
	if fn.Body != nil {
		s.scan(ctx, fn.Body, from)
	}
}

func (s *referenceScanner) identifier(id *ast.Ident, from InspectionFrom) {
	if id.Name == "_" {
		return
	}
	info := s.pkg.TypesInfo
	obj, used := info.Uses[id]
	_, defined := info.Defs[id]
	if !used && !defined {
		s.err = ErrInspectionIncomplete
		return
	}
	if obj == nil {
		return
	}
	use := s.calls[id]
	if use == "" {
		use = "reference"
		if _, ok := obj.(*types.Func); ok {
			use = "value"
		}
	}
	s.record(semanticOrigin(obj), id.Pos(), use, from)
}

func (s *referenceScanner) record(obj types.Object, pos token.Pos, use string, from InspectionFrom) {
	record := s.recorder(obj)
	if record == nil {
		return
	}
	if ref, ok := s.reference(pos, use, from); ok {
		record(ref)
	}
}

// reference returns false and keeps the error when the position has no source site.
func (s *referenceScanner) reference(pos token.Pos, use string, from InspectionFrom) (InspectionReference, bool) {
	site, err := semanticSite(s.pkg, s.build.root, pos)
	if err != nil {
		s.err = err
		return InspectionReference{}, false
	}
	return InspectionReference{Package: s.identity, Site: site, Use: use, From: from}, true
}

// functionCall records a call of a function value. A conversion and a call of
// a builtin function call no function value. The calls in the body of a
// function literal belong to the enclosing declaration.
func (s *referenceScanner) functionCall(call *ast.CallExpr, from InspectionFrom) {
	info := s.pkg.TypesInfo
	if _, literal := ast.Unparen(call.Fun).(*ast.FuncLit); literal || info.Types[call.Fun].IsType() || info.Types[call.Fun].IsBuiltin() {
		return
	}
	if _, declared := typeutil.Callee(info, call).(*types.Func); declared {
		return
	}
	pos := call.Lparen
	if id := calleeIdentifier(info, call.Fun); id != nil {
		pos = id.Pos()
	}
	s.record(nil, pos, dynamicCallUse, from)
}

// functionRange records the call that a range over a function value makes.
func (s *referenceScanner) functionRange(stmt *ast.RangeStmt, from InspectionFrom) {
	typ := s.pkg.TypesInfo.TypeOf(stmt.X)
	if typ == nil {
		s.err = ErrInspectionIncomplete
		return
	}
	if function, _ := functionType(typ); function {
		s.record(nil, stmt.Range, dynamicCallUse, from)
	}
}

// functionType reports whether a range operand is a function. For a type
// parameter, it reads the constraint. The compiler permits a range only if all
// permitted types have one underlying type, so one function type is sufficient.
// It gives limited=false for a constraint that permits all types.
func functionType(typ types.Type) (function, limited bool) {
	switch typ := typ.Underlying().(type) {
	case *types.Signature:
		return true, true
	case *types.Interface:
		// A type must be in each embedded element.
		for element := range typ.EmbeddedTypes() {
			if f, l := functionType(element); l {
				function = f && (function || !limited)
				limited = true
			}
		}
		return function, limited
	case *types.Union:
		for term := range typ.Terms() {
			f, l := functionType(term.Type())
			if !l {
				return false, false
			}
			function = function || f
		}
		return function, true
	default:
		return false, true
	}
}

func (s *referenceScanner) selection(expr *ast.SelectorExpr) {
	info := s.pkg.TypesInfo
	if ident, ok := expr.X.(*ast.Ident); ok {
		if _, ok := info.Uses[ident].(*types.PkgName); ok {
			return
		}
	}
	sel := info.Selections[expr]
	if sel == nil || semanticOrigin(sel.Obj()) != semanticOrigin(info.Uses[expr.Sel]) {
		s.err = ErrInspectionIncomplete
	}
}

func (s *referenceScanner) call(call *ast.CallExpr) {
	info := s.pkg.TypesInfo
	id := calleeIdentifier(info, call.Fun)
	if id == nil {
		return
	}
	obj := info.Uses[id]
	if obj == nil {
		s.err = ErrInspectionIncomplete
		return
	}
	if fn := typeutil.StaticCallee(info, call); fn != nil {
		if semanticOrigin(fn) != semanticOrigin(obj) {
			s.err = ErrInspectionIncomplete
			return
		}
		s.calls[id] = "call"
		return
	}
	target := typeutil.Callee(info, call)
	if target == nil {
		return
	}
	switch target.(type) {
	case *types.Var, *types.Func:
		if semanticOrigin(target) != semanticOrigin(obj) {
			s.err = ErrInspectionIncomplete
			return
		}
		s.calls[id] = "dynamic-call"
	}
}

func calleeIdentifier(info *types.Info, expr ast.Expr) *ast.Ident {
	switch expr := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return expr
	case *ast.SelectorExpr:
		return expr.Sel
	case *ast.IndexExpr:
		id := calleeIdentifier(info, expr.X)
		if _, ok := info.Instances[id]; ok {
			return id
		}
	case *ast.IndexListExpr:
		id := calleeIdentifier(info, expr.X)
		if _, ok := info.Instances[id]; ok {
			return id
		}
	}
	return nil
}

func semanticOrigin(obj types.Object) types.Object {
	switch obj := obj.(type) {
	case *types.Func:
		return obj.Origin()
	case *types.Var:
		return obj.Origin()
	default:
		return obj
	}
}
