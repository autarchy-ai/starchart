package code

import (
	"context"
	"go/types"
	"slices"
)

// InspectImplements compares two selected production types from one build.
func InspectImplements(ctx context.Context, dir string, typ, iface Selector) (ImplementsInspection, error) {
	return inspectImplementsWithLoader(ctx, dir, typ, iface, load)
}

func inspectImplementsWithLoader(ctx context.Context, dir string, typ, iface Selector, query inspectionLoader) (ImplementsInspection, error) {
	b, err := loadInspection(ctx, dir, false, false, query, nil)
	if err != nil {
		return ImplementsInspection{}, err
	}
	typesFound, err := b.selectDeclarations(ctx, typ, true)
	if err != nil {
		return ImplementsInspection{}, err
	}
	interfaces, err := b.selectDeclarations(ctx, iface, false)
	if err != nil {
		return ImplementsInspection{}, err
	}
	t, i := typesFound[0], interfaces[0]
	value := types.Unalias(t.object.Type())
	if !validType(value) {
		return ImplementsInspection{}, ErrInspectionIncomplete
	}
	target, supported, err := selectedInterface(i)
	if err != nil {
		return ImplementsInspection{}, err
	}
	r := ImplementsInspection{Version: "1", Query: "implements", Scope: b.report.Scope, Gaps: semanticGaps(b.report.Gaps), Type: t.report, Interface: i.report}
	if r.Type.Site == nil || r.Interface.Site == nil {
		r.Gaps = append(r.Gaps, "site")
	}
	if unresolvedType(t.object.Type()) || !supported {
		r.Gaps = append(r.Gaps, "types")
	} else {
		if err := ctx.Err(); err != nil {
			return ImplementsInspection{}, err
		}
		r.Value = new(types.Implements(value, target))
		r.Pointer = new(types.Implements(types.NewPointer(value), target))
	}
	slices.Sort(r.Gaps)
	r.Gaps = slices.Compact(r.Gaps)
	return r, nil
}

func validType(typ types.Type) bool { return typ != nil && typ != types.Typ[types.Invalid] }

// selectedInterface returns false for an interface with unresolved type
// parameters or type elements, because no method set decides its satisfaction.
func selectedInterface(d selectedDeclaration) (*types.Interface, bool, error) {
	typ := types.Unalias(d.object.Type())
	if !validType(typ) {
		return nil, false, ErrInspectionIncomplete
	}
	iface, ok := typ.Underlying().(*types.Interface)
	if d.report.Kind != declarationType || !ok {
		return nil, false, ErrInspectionInterface
	}
	return iface, !unresolvedType(d.object.Type()) && iface.IsMethodSet(), nil
}

func unresolvedType(typ types.Type) bool {
	if alias, ok := typ.(*types.Alias); ok && alias.TypeParams().Len() > 0 {
		return true
	}
	named, ok := types.Unalias(typ).(*types.Named)
	return ok && named.TypeParams().Len() > named.TypeArgs().Len()
}
