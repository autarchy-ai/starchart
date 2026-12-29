package code

import (
	"cmp"
	"context"
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// InspectImplementations lists the module types that implement one interface,
// the methods that satisfy it and the sites that require it.
func InspectImplementations(ctx context.Context, dir string, tests bool, iface Selector) (ImplementationsInspection, error) {
	return inspectImplementationsWithLoader(ctx, dir, tests, iface, load)
}

func inspectImplementationsWithLoader(ctx context.Context, dir string, tests bool, iface Selector, query inspectionLoader) (ImplementationsInspection, error) {
	b, err := loadInspection(ctx, dir, tests, false, query, nil)
	if err != nil {
		return ImplementationsInspection{}, err
	}
	declarations, err := b.selectDeclarations(ctx, iface, false)
	if err != nil {
		return ImplementationsInspection{}, err
	}
	companions, err := inspectionCompanions(ctx, b.graph)
	if err != nil {
		return ImplementationsInspection{}, err
	}
	definitions, err := interfaceDefinitions(b.graph)
	if err != nil {
		return ImplementationsInspection{}, err
	}
	q := implementationQuery{packageCopies: newPackageCopies(b.graph), build: b, companions: companions, definitions: definitions, gaps: semanticGaps(b.report.Gaps)}
	for _, d := range declarations {
		if err = q.addTarget(ctx, d); err != nil {
			return ImplementationsInspection{}, err
		}
	}
	if err = q.scan(ctx); err != nil {
		return ImplementationsInspection{}, err
	}
	r := ImplementationsInspection{Version: "1", Query: "implementations", Scope: b.report.Scope, Results: []InspectionImplementationResult{}}
	for _, t := range q.targets {
		result, err := q.result(t)
		if err != nil {
			return ImplementationsInspection{}, err
		}
		r.Results = append(r.Results, result)
	}
	slices.Sort(q.gaps)
	r.Gaps = slices.Compact(q.gaps)
	slices.SortFunc(r.Results, func(a, b InspectionImplementationResult) int {
		return compareSemanticDeclaration(a.Interface, b.Interface)
	})
	return r, nil
}

type implementationQuery struct {
	packageCopies

	build      inspectionBuild
	companions map[string]bool
	// definitions has the source type of each type that a declaration defines
	// from an interface.
	definitions map[*types.TypeName]types.Type
	targets     []*interfaceTarget
	gaps        []string
}

// interfaceTarget is one variant of the selected interface with its evidence.
type interfaceTarget struct {
	declaration selectedDeclaration
	definitions map[*types.TypeName]types.Type
	iface       *types.Interface
	methods     map[string]*types.Func
	types       map[*types.TypeName]*matchingType
	otherUses   []InspectionReference
	unresolved  []InspectionCall
}

// matchingType is a declared type. Its items are the declared type itself, or
// the matching instances of a generic type that does not match for all arguments.
type matchingType struct {
	declaration InspectionDeclaration
	instances   bool
	items       []*implementation
}

// implementation has the text of its type arguments, or none for a declared type.
type implementation struct {
	typ       types.Type
	arguments []string
	uses      []InspectionReference
}

// addTarget matches the types of the module with one variant of the interface.
func (q *implementationQuery) addTarget(ctx context.Context, d selectedDeclaration) error {
	iface, supported, err := selectedInterface(d)
	if err != nil {
		return err
	}
	if d.report.Site == nil {
		q.gaps = append(q.gaps, "site")
	}
	t := &interfaceTarget{declaration: d, definitions: q.definitions, iface: iface, methods: map[string]*types.Func{}, types: map[*types.TypeName]*matchingType{}}
	q.targets = append(q.targets, t)
	if !supported {
		q.gaps = append(q.gaps, "types")
		t.iface = nil
		return nil
	}
	for m := range iface.Methods() {
		t.methods[m.Id()] = m
	}
	for _, entry := range q.build.entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !q.compatible(entry.pkg.PkgPath, entry.pkg.ForTest, d.pkg) {
			continue
		}
		if err := q.matchPackage(t, entry.pkg); err != nil {
			return err
		}
	}
	for _, entry := range q.build.entries {
		for _, instance := range entry.pkg.TypesInfo.Instances {
			t.instance(instance.Type)
		}
	}
	return nil
}

// matchPackage reads the types that one package declares.
func (q *implementationQuery) matchPackage(t *interfaceTarget, p *packages.Package) error {
	for _, name := range p.Types.Scope().Names() {
		obj, ok := p.Types.Scope().Lookup(name).(*types.TypeName)
		if !ok || obj.IsAlias() {
			continue
		}
		if !validType(obj.Type()) {
			return ErrInspectionIncomplete
		}
		if types.IsInterface(obj.Type()) {
			continue
		}
		if err := q.matchType(t, p, obj); err != nil {
			return err
		}
	}
	return nil
}

// matchType adds a type that matches, or a generic type that can match with
// some arguments.
func (q *implementationQuery) matchType(t *interfaceTarget, p *packages.Package, obj *types.TypeName) error {
	match, err := t.match(obj.Type())
	if err != nil || match == nil {
		return err
	}
	d, err := q.build.selectedDeclaration(p, obj, declarationType, "", q.companions)
	if err != nil {
		return err
	}
	if d.report.Site == nil {
		if strings.HasPrefix(obj.Name(), "_C") {
			return nil // Cgo generates this name.
		}
		q.gaps = append(q.gaps, "site")
	}
	if match.instances {
		q.gaps = append(q.gaps, "instances")
	}
	match.declaration = d.report
	t.types[obj] = match
	return nil
}

// match returns nil for a type that cannot implement the interface.
func (t *interfaceTarget) match(typ types.Type) (*matchingType, error) {
	named, generic := typ.(*types.Named)
	generic = generic && named.TypeParams().Len() > 0
	if !generic {
		if !t.implementedBy(typ) {
			return nil, nil //nolint:nilnil // The type is not an implementation.
		}
		return &matchingType{items: []*implementation{{typ: typ}}}, nil
	}
	parameters := make([]types.Type, 0, named.TypeParams().Len())
	for p := range named.TypeParams().TypeParams() {
		parameters = append(parameters, p)
	}
	all, err := types.Instantiate(nil, named, parameters, false)
	if err != nil {
		return nil, ErrInspectionIncomplete
	}
	if t.implementedBy(all) {
		return &matchingType{items: []*implementation{{typ: all}}}, nil
	}
	possible, err := t.possible(named, all)
	if err != nil || !possible {
		return nil, err
	}
	return &matchingType{instances: true}, nil
}

func (t *interfaceTarget) implementedBy(typ types.Type) bool {
	return types.Implements(typ, t.iface) || types.Implements(types.NewPointer(typ), t.iface)
}

// possible reports whether some type arguments can give each method the
// signature of the interface. A signature that a new argument does not change
// contains no type parameter.
func (t *interfaceTarget) possible(named *types.Named, all types.Type) (bool, error) {
	argument := types.NewNamed(types.NewTypeName(0, nil, "argument", nil), types.NewStruct(nil, nil), nil)
	other, err := types.Instantiate(nil, named, slices.Repeat([]types.Type{argument}, named.TypeParams().Len()), false)
	if err != nil {
		return false, ErrInspectionIncomplete
	}
	allMethods, otherMethods := types.NewMethodSet(types.NewPointer(all)), types.NewMethodSet(types.NewPointer(other))
	for _, m := range t.methods {
		a, b := allMethods.Lookup(m.Pkg(), m.Name()), otherMethods.Lookup(m.Pkg(), m.Name())
		if a == nil || b == nil || !types.Identical(a.Type(), m.Type()) && types.Identical(a.Type(), b.Type()) {
			return false, nil
		}
	}
	return true, nil
}

// instance finds the item of a type. It adds an instance that matches. It
// returns nil for a type that is not in the list.
func (t *interfaceTarget) instance(typ types.Type) *implementation {
	named, ok := types.Unalias(typ).(*types.Named)
	if !ok {
		return nil
	}
	match := t.types[named.Obj()]
	if match == nil {
		return nil
	}
	if !match.instances {
		return match.items[0]
	}
	for _, item := range match.items {
		if types.Identical(item.typ, named) {
			return item
		}
	}
	if slices.ContainsFunc(slices.Collect(named.TypeArgs().Types()), open) || !t.implementedBy(named) {
		return nil
	}
	item := &implementation{typ: named, arguments: typeArguments(named)}
	match.items = append(match.items, item)
	return item
}

func typeArguments(named *types.Named) []string {
	texts := make([]string, 0, named.TypeArgs().Len())
	for argument := range named.TypeArgs().Types() {
		texts = append(texts, types.TypeString(uniform(argument), (*types.Package).Path))
	}
	return texts
}

// open reports whether a type contains a type parameter. Two interface literals
// with equal methods are identical, so only the methods count for them.
func open(typ types.Type) bool {
	switch typ := typ.(type) {
	case *types.TypeParam:
		return true
	case *types.Alias:
		return open(types.Unalias(typ))
	case *types.Named:
		return slices.ContainsFunc(slices.Collect(typ.TypeArgs().Types()), open)
	case *types.Map:
		return open(typ.Key()) || open(typ.Elem())
	case interface{ Elem() types.Type }:
		return open(typ.Elem())
	case *types.Signature:
		return slices.ContainsFunc(slices.Concat(tupleTypes(typ.Params()), tupleTypes(typ.Results())), open)
	case *types.Struct:
		return slices.ContainsFunc(slices.Collect(typ.Fields()), func(f *types.Var) bool { return open(f.Type()) })
	case *types.Interface:
		return slices.ContainsFunc(slices.Collect(typ.Methods()), func(m *types.Func) bool { return open(m.Type()) })
	default:
		return false
	}
}

// scan reads the source of each package variant one time.
func (q *implementationQuery) scan(ctx context.Context) error {
	for _, entry := range q.build.entries {
		s := newReferenceScanner(q.build, entry, func(types.Object) func(InspectionReference) { return nil })
		s.visit = func(n ast.Node, from InspectionFrom) { q.visit(s, n, from) }
		typed, err := s.scanFiles(ctx)
		if err != nil {
			return err
		}
		if !typed {
			q.gaps = append(q.gaps, "syntax")
		}
	}
	return nil
}

func (q *implementationQuery) visit(s *referenceScanner, n ast.Node, from InspectionFrom) {
	if selector, ok := n.(*ast.SelectorExpr); ok {
		q.interfaceUse(s, selector, from)
		return
	}
	for _, r := range requirements(s.pkg.TypesInfo, n) {
		for _, t := range q.targets {
			switch {
			case t.requiredBy(r.destination):
				t.addUse(s, r, from)
			case t.openSite(r):
				q.gaps = append(q.gaps, "instances")
			}
		}
	}
}

// addUse records a concrete source type. An interface or a type parameter
// names no concrete type.
func (t *interfaceTarget) addUse(s *referenceScanner, r requirement, from InspectionFrom) {
	if !validType(r.source) {
		s.err = cmp.Or(s.err, ErrInspectionIncomplete)
		return
	}
	if r.source == types.Typ[types.UntypedNil] || types.IsInterface(r.source) {
		return
	}
	ref, ok := s.reference(r.pos, r.use, from)
	if !ok {
		return
	}
	typ := types.Unalias(r.source)
	if pointer, ok := typ.(*types.Pointer); ok {
		typ = pointer.Elem()
	}
	if item := t.instance(typ); item != nil {
		item.uses = append(item.uses, ref)
		return
	}
	t.otherUses = append(t.otherUses, ref)
}

// requiredBy reports whether each value of a destination must satisfy the
// selected interface. The constraint of a type parameter is a separate site.
func (t *interfaceTarget) requiredBy(destination types.Type) bool {
	if t.iface == nil || destination == nil {
		return false
	}
	_, parameter := types.Unalias(destination).(*types.TypeParam)
	return !parameter && t.requires(destination)
}

// requires reports whether a type is the selected interface, a definition from
// it or an interface that embeds it. Equal methods are not sufficient.
func (t *interfaceTarget) requires(typ types.Type) bool {
	return t.leadsTo(typ, func(typ types.Type) bool { return types.Identical(typ, t.declaration.object.Type()) })
}

// requiresOpen reports whether some type arguments of the enclosing declaration
// make a type require the selected interface.
func (t *interfaceTarget) requiresOpen(typ types.Type) bool {
	return t.leadsTo(typ, func(typ types.Type) bool { return canBeIdentical(typ, t.declaration.object.Type()) })
}

// openSite reports whether a concrete source has an open destination.
func (t *interfaceTarget) openSite(r requirement) bool {
	if t.iface == nil || r.destination == nil || r.source == nil || r.source == types.Typ[types.UntypedNil] || types.IsInterface(r.source) {
		return false
	}
	_, parameter := types.Unalias(r.destination).(*types.TypeParam)
	return !parameter && t.requiresOpen(r.destination)
}

// leadsTo tests a type, the sources of its definition and its embedded interfaces.
func (t *interfaceTarget) leadsTo(typ types.Type, accept func(types.Type) bool) bool {
	if accept(typ) {
		return true
	}
	if named, ok := types.Unalias(typ).(*types.Named); ok {
		source := t.definitions[named.Obj()]
		if source != nil && t.leadsTo(substitute(source, named.TypeParams(), slices.Collect(named.TypeArgs().Types())), accept) {
			return true
		}
	}
	iface, ok := typ.Underlying().(*types.Interface)
	return ok && slices.ContainsFunc(slices.Collect(iface.EmbeddedTypes()), func(e types.Type) bool { return t.leadsTo(e, accept) })
}

// interfaceDefinitions reads the declarations, because a defined type does not
// keep its source type.
func interfaceDefinitions(graph []*packages.Package) (map[*types.TypeName]types.Type, error) {
	definitions := map[*types.TypeName]types.Type{}
	for _, p := range graph {
		if p.TypesInfo == nil && len(p.Syntax) > 0 {
			return nil, ErrInspectionIncomplete
		}
		for _, file := range p.Syntax {
			ast.Inspect(file, func(n ast.Node) bool {
				if spec, ok := n.(*ast.TypeSpec); ok && !spec.Assign.IsValid() {
					addDefinition(definitions, p.TypesInfo, spec)
				}
				return true
			})
		}
	}
	return definitions, nil
}

func addDefinition(definitions map[*types.TypeName]types.Type, info *types.Info, spec *ast.TypeSpec) {
	obj, ok := info.Defs[spec.Name].(*types.TypeName)
	source := info.TypeOf(spec.Type)
	if _, named := source.(interface{ Obj() *types.TypeName }); ok && named && types.IsInterface(source) {
		definitions[obj] = source
	}
}

// has reports whether a method is a method of the selected interface. The
// methods of different instances have the same origin and different receivers.
func (t *interfaceTarget) has(fn *types.Func) bool {
	m := t.methods[fn.Id()]
	return m != nil && m.Origin() == fn.Origin() && types.Identical(m.Signature().Recv().Type(), fn.Signature().Recv().Type())
}

// interfaceReceiver follows the embedded fields to the type with the method.
func interfaceReceiver(selection *types.Selection) types.Type {
	typ := selection.Recv()
	for _, index := range selection.Index()[:len(selection.Index())-1] {
		if pointer, ok := typ.Underlying().(*types.Pointer); ok {
			typ = pointer.Elem()
		}
		if fields, ok := typ.Underlying().(*types.Struct); ok {
			typ = fields.Field(index).Type()
		}
	}
	if parameter, ok := types.Unalias(typ).(*types.TypeParam); ok {
		return parameter.Constraint()
	}
	return typ
}

// interfaceUse records a use of an interface method, which identifies no
// concrete type.
func (q *implementationQuery) interfaceUse(s *referenceScanner, n *ast.SelectorExpr, from InspectionFrom) {
	selection := s.pkg.TypesInfo.Selections[n]
	if selection == nil {
		return
	}
	fn, ok := selection.Obj().(*types.Func)
	if !ok {
		return
	}
	for _, t := range q.targets {
		if t.methods[fn.Id()] == nil {
			continue
		}
		if receiver := interfaceReceiver(selection); !t.has(fn) && !t.requires(receiver) {
			if t.requiresOpen(receiver) {
				q.gaps = append(q.gaps, "instances")
			}
			continue
		}
		ref, ok := s.reference(n.Sel.Pos(), cmp.Or(s.calls[n.Sel], valueUse), from)
		if !ok {
			return
		}
		callee, err := q.build.calleeDeclaration(q.packages, fn.Origin(), q.companions)
		if err != nil {
			s.err = err
			return
		}
		t.unresolved = append(t.unresolved, InspectionCall{InspectionReference: ref, Callee: callee})
	}
}

func (q *implementationQuery) result(t *interfaceTarget) (InspectionImplementationResult, error) {
	r := InspectionImplementationResult{
		Interface: t.declaration.report, Types: []InspectionImplementation{},
		OtherUses: append([]InspectionReference{}, t.otherUses...), Unresolved: append([]InspectionCall{}, t.unresolved...),
	}
	for _, match := range t.types {
		for _, item := range match.items {
			methods, err := q.satisfyingMethods(t, item.typ)
			if err != nil {
				return InspectionImplementationResult{}, err
			}
			implementation := InspectionImplementation{
				Declaration: match.declaration, TypeArguments: append([]string{}, item.arguments...), Methods: methods,
				Value: types.Implements(item.typ, t.iface), Pointer: types.Implements(types.NewPointer(item.typ), t.iface),
				Uses: append([]InspectionReference{}, item.uses...),
			}
			slices.SortFunc(implementation.Uses, compareSemanticReference)
			r.Types = append(r.Types, implementation)
		}
	}
	slices.SortFunc(r.Types, compareImplementation)
	slices.SortFunc(r.OtherUses, compareSemanticReference)
	slices.SortFunc(r.Unresolved, compareCall)
	return r, nil
}

// satisfyingMethods finds the declaration of each interface method in a type,
// also through embedded fields.
func (q *implementationQuery) satisfyingMethods(t *interfaceTarget, typ types.Type) ([]InspectionMethod, error) {
	methods := []InspectionMethod{}
	set := types.NewMethodSet(types.NewPointer(typ))
	for _, m := range t.methods {
		selection := set.Lookup(m.Pkg(), m.Name())
		if selection == nil {
			return nil, ErrInspectionIncomplete
		}
		fn, ok := selection.Obj().(*types.Func)
		if !ok {
			return nil, ErrInspectionIncomplete
		}
		declaration, err := q.build.calleeDeclaration(q.packages, fn.Origin(), q.companions)
		if err != nil {
			return nil, err
		}
		methods = append(methods, InspectionMethod{Name: m.Name(), Declaration: declaration})
	}
	slices.SortFunc(methods, compareMethod)
	return methods, nil
}
