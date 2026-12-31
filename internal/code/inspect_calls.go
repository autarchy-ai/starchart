package code

import (
	"cmp"
	"context"
	"go/types"
	"slices"

	"golang.org/x/tools/go/packages"
)

// CallQuery selects a declaration, the direction of the calls and an optional other end.
type CallQuery struct {
	Selector Selector
	Callers  bool
	To       Selector
}

// InspectCalls follows direct calls from one declaration in one typed build.
func InspectCalls(ctx context.Context, dir string, tests bool, query CallQuery) (CallInspection, error) {
	return inspectCallsWithLoader(ctx, dir, tests, query, load)
}

func inspectCallsWithLoader(ctx context.Context, dir string, tests bool, query CallQuery, loader inspectionLoader) (CallInspection, error) {
	b, err := loadInspection(ctx, dir, tests, false, loader, nil)
	if err != nil {
		return CallInspection{}, err
	}
	hasTo := query.To != (Selector{})
	selected, err := b.selectFunctions(ctx, query.Selector, !query.Callers)
	if err != nil {
		return CallInspection{}, err
	}
	var others []selectedDeclaration
	if hasTo {
		if others, err = b.selectFunctions(ctx, query.To, query.Callers); err != nil {
			return CallInspection{}, err
		}
	}
	g, err := b.callGraph(ctx)
	if err != nil {
		return CallInspection{}, err
	}
	r := CallInspection{Version: "1", Query: "callees", Scope: b.report.Scope, Gaps: semanticGaps(b.report.Gaps), Results: []InspectionCallResult{}}
	if query.Callers {
		r.Query = "callers"
	}
	if len(g.untyped) > 0 {
		r.Gaps = append(r.Gaps, "syntax")
	}
	if slices.ContainsFunc(slices.Concat(selected, others), func(d selectedDeclaration) bool { return d.report.Site == nil }) {
		r.Gaps = append(r.Gaps, "site")
	}
	slices.Sort(r.Gaps)
	r.Gaps = slices.Compact(r.Gaps)
	for _, d := range selected {
		results, err := g.results(ctx, d, others, query.Callers, hasTo)
		if err != nil {
			return CallInspection{}, err
		}
		r.Results = append(r.Results, results...)
	}
	slices.SortFunc(r.Results, compareCallResult)
	return r, nil
}

// selectFunctions selects the variants of one function or method. A caller
// must have a body in the module.
func (b inspectionBuild) selectFunctions(ctx context.Context, selector Selector, caller bool) ([]selectedDeclaration, error) {
	declarations, err := b.selectDeclarations(ctx, selector, false)
	if err != nil {
		return nil, err
	}
	for _, d := range declarations {
		switch d.report.Kind {
		case declarationFunc, declarationMethod:
		case declarationInterfaceMethod:
			if caller {
				return nil, ErrInspectionFunction
			}
		default:
			return nil, ErrInspectionFunction
		}
		if caller && !slices.ContainsFunc(b.entries, func(e inspectedPackage) bool { return e.pkg == d.pkg }) {
			return nil, ErrInspectionSource
		}
	}
	return declarations, nil
}

// functionUse is one use in the source of caller. The caller is nil in a
// package initializer, and the callee is nil for a function value.
type functionUse struct {
	caller, callee *types.Func
	call           InspectionCall
}

// callGraph has the uses of all functions and methods in the module. Its nodes
// are type objects, so an edge always leads to the package copy that the
// caller imports.
type callGraph struct {
	packageCopies

	callees, callers   map[*types.Func][]functionUse
	direct, unresolved []functionUse
	directByPkg        map[InspectionSelector][]functionUse
	unresolvedByPkg    map[InspectionSelector][]functionUse
	unresolvedByCaller map[*types.Func][]functionUse
	untyped            map[InspectionSelector]bool
}

// callGraph scans the original source of each package variant. Any package
// variant with a file that lacks typed original syntax is recorded in untyped.
func (b inspectionBuild) callGraph(ctx context.Context) (*callGraph, error) {
	g := &callGraph{
		packageCopies:      newPackageCopies(b.graph),
		callees:            map[*types.Func][]functionUse{},
		callers:            map[*types.Func][]functionUse{},
		directByPkg:        map[InspectionSelector][]functionUse{},
		unresolvedByPkg:    map[InspectionSelector][]functionUse{},
		unresolvedByCaller: map[*types.Func][]functionUse{},
		untyped:            map[InspectionSelector]bool{},
	}
	var uses []functionUse
	for _, entry := range b.entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var scanner *referenceScanner
		scanner = newReferenceScanner(b, entry, func(obj types.Object) func(InspectionReference) {
			callee, function := obj.(*types.Func)
			if obj != nil && !function {
				return nil
			}
			return func(ref InspectionReference) {
				uses = append(uses, functionUse{caller: scanner.caller, callee: callee, call: InspectionCall{InspectionReference: ref}})
			}
		})
		typed, err := scanner.scanFiles(ctx)
		if err != nil {
			return nil, err
		}
		if !typed {
			g.untyped[scanner.identity.Selector()] = true
		}
	}
	if err := b.addCallees(ctx, g.packages, uses); err != nil {
		return nil, err
	}
	g.add(uses)
	return g, nil
}

// addCallees gives each use the declaration of its callee.
func (b inspectionBuild) addCallees(ctx context.Context, owners map[*types.Package]*packages.Package, uses []functionUse) error {
	companions, err := inspectionCompanions(ctx, b.graph)
	if err != nil {
		return err
	}
	declarations := map[*types.Func]*InspectionDeclaration{nil: nil}
	for i, use := range uses {
		if err = ctx.Err(); err != nil {
			return err
		}
		d, known := declarations[use.callee]
		if !known {
			if d, err = b.calleeDeclaration(owners, use.callee, companions); err != nil {
				return err
			}
			declarations[use.callee] = d
		}
		uses[i].call.Callee = d
	}
	return nil
}

// calleeDeclaration returns nil for a method of an interface that no package declares.
func (b inspectionBuild) calleeDeclaration(owners map[*types.Package]*packages.Package, fn *types.Func, companions map[string]bool) (*InspectionDeclaration, error) {
	kind, receiver := declarationFunc, ""
	if typ := methodReceiver(fn); typ != nil {
		named, ok := typ.(*types.Named)
		if !ok || fn.Pkg() == nil || named.Obj().Parent() != fn.Pkg().Scope() {
			return nil, nil //nolint:nilnil // The source names no package declaration.
		}
		kind, receiver = declarationMethod, named.Obj().Name()
		if types.IsInterface(named) {
			kind = declarationInterfaceMethod
		}
	}
	p := owners[fn.Pkg()]
	if p == nil {
		return nil, ErrInspectionIncomplete
	}
	if err := semanticPackage(p); err != nil {
		return nil, err
	}
	d, err := b.selectedDeclaration(p, fn, kind, receiver, companions)
	return &d.report, err
}

// add sorts the uses. The order of the callees decides between equal paths.
func (g *callGraph) add(uses []functionUse) {
	slices.SortFunc(uses, func(a, b functionUse) int { return compareCall(a.call, b.call) })
	for _, use := range uses {
		pkg := use.call.Package.Selector()
		if use.call.Use != callUse {
			g.unresolved = append(g.unresolved, use)
			g.unresolvedByPkg[pkg] = append(g.unresolvedByPkg[pkg], use)
			if use.caller != nil {
				g.unresolvedByCaller[use.caller] = append(g.unresolvedByCaller[use.caller], use)
			}
			continue
		}
		g.direct = append(g.direct, use)
		g.directByPkg[pkg] = append(g.directByPkg[pkg], use)
		if use.caller != nil {
			g.callees[use.caller] = append(g.callees[use.caller], use)
			g.callers[use.callee] = append(g.callers[use.callee], use)
		}
	}
	for _, calls := range g.callees {
		slices.SortStableFunc(calls, func(a, b functionUse) int { return compareCallee(a.call.Callee, b.call.Callee) })
	}
	for _, calls := range g.directByPkg {
		slices.SortStableFunc(calls, func(a, b functionUse) int { return compareCallee(a.call.Callee, b.call.Callee) })
	}
}

// results gives one result for the declaration, or one for each other end.
func (g *callGraph) results(ctx context.Context, d selectedDeclaration, others []selectedDeclaration, callers, hasTo bool) ([]InspectionCallResult, error) {
	fn := functionObject(d)
	if !hasTo {
		result, err := g.connected(ctx, fn, callers)
		result.Declaration = d.report
		return []InspectionCallResult{result}, err
	}
	results := make([]InspectionCallResult, 0, len(others))
	for _, other := range others {
		from, to := fn, functionObject(other)
		if callers {
			from, to = to, from
		}
		result, err := g.path(ctx, from, to)
		if err != nil {
			return nil, err
		}
		result.Declaration, result.To = d.report, &other.report
		results = append(results, result)
	}
	return results, nil
}

// functionObject gives the graph node of a declaration that selectFunctions accepts.
func functionObject(d selectedDeclaration) *types.Func {
	fn, _ := semanticOrigin(d.object).(*types.Func)
	return fn
}

// connected gives all direct calls that lead to fn, or that start at fn.
func (g *callGraph) connected(ctx context.Context, fn *types.Func, callers bool) (InspectionCallResult, error) {
	edges, target := g.callees, callee
	if callers {
		edges, target = g.callers, caller
	}
	_, reached, err := searchPaths(ctx, fn, func(f *types.Func) []functionUse { return edges[f] }, target, func(*types.Func) bool { return false })
	if err != nil {
		return InspectionCallResult{}, err
	}
	if !callers {
		return InspectionCallResult{Calls: callsOf(g.direct, isCaller(reached)), Unresolved: callsOf(g.unresolved, isCaller(reached))}, nil
	}
	nodes := functionSet(reached)
	hidden := g.possibleUses(reached)
	return InspectionCallResult{
		Calls:      callsOf(g.direct, func(u functionUse) bool { return nodes[u.callee] }),
		Unresolved: callsOf(g.unresolved, func(u functionUse) bool { return nodes[u.callee] || hidden(u) }),
	}, nil
}

// path gives the first shortest path of direct calls between two declarations.
func (g *callGraph) path(ctx context.Context, from, to *types.Func) (InspectionCallResult, error) {
	found := false
	previous, nodes, err := searchPaths(ctx, from, func(f *types.Func) []functionUse { return g.callees[f] }, callee, func(f *types.Func) bool {
		found = f == to
		return found
	})
	if err != nil {
		return InspectionCallResult{}, err
	}
	var steps []functionUse
	if found {
		if steps, _, err = reconstructInspectionPath(ctx, previous, from, to); err != nil {
			return InspectionCallResult{}, err
		}
		nodes = []*types.Func{from}
		for _, step := range steps {
			nodes = append(nodes, step.callee)
		}
	}
	return InspectionCallResult{
		Found:      &found,
		Calls:      callsOf(steps, func(functionUse) bool { return true }),
		Unresolved: callsOf(g.unresolved, isCaller(nodes)),
	}, nil
}

func caller(u functionUse) *types.Func { return u.caller }

func callee(u functionUse) *types.Func { return u.callee }

func isCaller(functions []*types.Func) func(functionUse) bool {
	nodes := functionSet(functions)
	return func(u functionUse) bool { return nodes[u.caller] }
}

func functionSet(functions []*types.Func) map[*types.Func]bool {
	set := make(map[*types.Func]bool, len(functions))
	for _, fn := range functions {
		set[fn] = true
	}
	return set
}

func callsOf(uses []functionUse, keep func(functionUse) bool) []InspectionCall {
	calls := []InspectionCall{}
	for _, use := range uses {
		if keep(use) {
			calls = append(calls, use.call)
		}
	}
	return calls
}

// possibleUses selects the uses of interface methods that can lead to one of
// the concrete methods. The method shape is necessary but not sufficient.
func (g *callGraph) possibleUses(methods []*types.Func) func(functionUse) bool {
	shapes := map[methodShape][]*types.Func{}
	for _, fn := range methods {
		if receiver := methodReceiver(fn); receiver != nil && !types.IsInterface(receiver) {
			shapes[functionShape(fn)] = append(shapes[functionShape(fn)], fn)
		}
	}
	return func(u functionUse) bool {
		if u.callee == nil {
			return false
		}
		if receiver := methodReceiver(u.callee); receiver == nil || !types.IsInterface(receiver) {
			return false
		}
		source := ""
		if u.call.Package.ForTest != nil {
			source = *u.call.Package.ForTest
		}
		return slices.ContainsFunc(shapes[functionShape(u.callee)], func(fn *types.Func) bool {
			return g.compatible(u.call.Package.Path, source, g.packages[fn.Pkg()])
		})
	}
}

// functionShape has the package path in the name of a private method.
func functionShape(fn *types.Func) methodShape {
	sig := fn.Signature()
	return methodShape{fn.Id(), sig.Params().Len(), sig.Results().Len()}
}

// packageCopies finds the package of a type object and the copies of each package.
type packageCopies struct {
	packages map[*types.Package]*packages.Package
	// copies has the path of each package and the test that compiles it.
	copies map[[2]string]bool
}

func newPackageCopies(graph []*packages.Package) packageCopies {
	c := packageCopies{packages: map[*types.Package]*packages.Package{}, copies: map[[2]string]bool{}}
	for _, p := range graph {
		c.packages[p.Types] = p
		c.copies[[2]string{p.PkgPath, p.ForTest}] = true
	}
	return c
}

// compatible reports whether one build can contain two package copies. A test
// build replaces each production package that it compiles again.
func (c packageCopies) compatible(path, forTest string, target *packages.Package) bool {
	test := cmp.Or(forTest, target.ForTest)
	return test == "" || c.contains(path, forTest, test) && c.contains(target.PkgPath, target.ForTest, test)
}

// contains reports whether the build of a test contains one copy of a package.
func (c packageCopies) contains(path, forTest, test string) bool {
	return forTest == test || forTest == "" && !c.copies[[2]string{path, test}]
}
