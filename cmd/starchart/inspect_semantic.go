package main

import (
	"context"
	"encoding/json"
	"io"

	"github.com/autarchy-ai/starchart/internal/code"
)

func inspectionRenderer(ctx context.Context, dir string, opts inspectOptions) (func(io.Writer) error, error) {
	if opts.path {
		r, err := code.InspectPath(ctx, dir, opts.tests, opts.from, opts.to)
		return func(w io.Writer) error { return renderInspectionPath(w, r, opts.json) }, err
	}
	if opts.report.unit != "" {
		return inspectImports(ctx, dir, opts)
	}
	if opts.api != "" {
		text, err := inspectAPI(ctx, dir, opts)
		return func(w io.Writer) error { return inspectMessage(w, text) }, err
	}
	if opts.suggest {
		r, err := inspectOwners(ctx, dir, opts)
		return func(w io.Writer) error { return renderOwnershipInspection(w, r, opts.json) }, err
	}
	if opts.snapshot != "" {
		data, err := inspectSnapshot(ctx, dir, opts)
		return func(w io.Writer) error { return inspectMessage(w, string(data)) }, err
	}
	if opts.impact {
		r, err := inspectImpact(ctx, dir, opts)
		return func(w io.Writer) error { return renderImpact(w, r, opts.json) }, err
	}
	if opts.symbol != (code.Selector{}) {
		r, err := code.InspectSymbol(ctx, dir, opts.tests, opts.symbol)
		return func(w io.Writer) error { return renderSymbolInspection(w, r, opts.json) }, err
	}
	if opts.callers != (code.Selector{}) || opts.callees != (code.Selector{}) {
		query := code.CallQuery{Selector: opts.callees, To: opts.callEnd}
		if opts.callers != (code.Selector{}) {
			query.Selector, query.Callers = opts.callers, true
		}
		r, err := code.InspectCalls(ctx, dir, opts.tests, query)
		return func(w io.Writer) error { return renderCallInspection(w, r, opts.json) }, err
	}
	if opts.typ != (code.Selector{}) {
		r, err := code.InspectImplements(ctx, dir, opts.typ, opts.iface)
		return func(w io.Writer) error { return renderImplementsInspection(w, r, opts.json) }, err
	}
	if opts.iface != (code.Selector{}) {
		r, err := code.InspectImplementations(ctx, dir, opts.tests, opts.iface)
		return func(w io.Writer) error { return renderImplementationsInspection(w, r, opts.json) }, err
	}
	r, err := code.Inspect(ctx, dir, opts.tests)
	return func(w io.Writer) error { return renderInspection(w, r, opts.json) }, err
}

func renderSymbolInspection(w io.Writer, r code.SymbolInspection, jsonOutput bool) error {
	if jsonOutput {
		return json.NewEncoder(w).Encode(r)
	}
	if err := renderSemanticHeader(w, r.Query, r.Version, r.Scope, r.Gaps); err != nil {
		return err
	}
	for _, result := range r.Results {
		if err := renderSymbolResult(w, result); err != nil {
			return err
		}
	}
	return nil
}

func renderSymbolResult(w io.Writer, r code.InspectionSymbolResult) error {
	if err := renderDeclaration(w, r.Declaration); err != nil {
		return err
	}
	return renderReferences(w, "  reference", r.References)
}

func renderDeclaration(w io.Writer, d code.InspectionDeclaration) error {
	return inspectionLine(w, "declaration %s %s %s %s %s\n", d.Package, d.Kind, d.Receiver, d.Name, d.Site)
}

func renderCallInspection(w io.Writer, r code.CallInspection, jsonOutput bool) error {
	if jsonOutput {
		return json.NewEncoder(w).Encode(r)
	}
	if err := renderSemanticHeader(w, r.Query, r.Version, r.Scope, r.Gaps); err != nil {
		return err
	}
	for _, result := range r.Results {
		if err := renderCallResult(w, result); err != nil {
			return err
		}
	}
	return nil
}

func renderCallResult(w io.Writer, r code.InspectionCallResult) error {
	if err := renderDeclaration(w, r.Declaration); err != nil {
		return err
	}
	if r.To != nil {
		if err := inspectionLine(w, "  to %s found=%s\n", r.To, r.Found); err != nil {
			return err
		}
	}
	if err := renderCalls(w, "  call", r.Calls); err != nil {
		return err
	}
	return renderCalls(w, "  unresolved", r.Unresolved)
}

func renderCalls(w io.Writer, label string, calls []code.InspectionCall) error {
	for _, c := range calls {
		if err := inspectionLine(w, label+" %s %s %s from=%s callee=%s\n", c.Package, c.Site, c.Use, c.From, c.Callee); err != nil {
			return err
		}
	}
	return nil
}

func renderImplementsInspection(w io.Writer, r code.ImplementsInspection, jsonOutput bool) error {
	if jsonOutput {
		return json.NewEncoder(w).Encode(r)
	}
	if err := renderSemanticHeader(w, r.Query, r.Version, r.Scope, r.Gaps); err != nil {
		return err
	}
	if err := inspectionLine(w, "type %s\n", r.Type); err != nil {
		return err
	}
	if err := inspectionLine(w, "interface %s\n", r.Interface); err != nil {
		return err
	}
	return inspectionLine(w, "value %s pointer %s\n", r.Value, r.Pointer)
}

func renderImplementationsInspection(w io.Writer, r code.ImplementationsInspection, jsonOutput bool) error {
	if jsonOutput {
		return json.NewEncoder(w).Encode(r)
	}
	if err := renderSemanticHeader(w, r.Query, r.Version, r.Scope, r.Gaps); err != nil {
		return err
	}
	for _, result := range r.Results {
		if err := renderImplementationResult(w, result); err != nil {
			return err
		}
	}
	return nil
}

func renderImplementationResult(w io.Writer, r code.InspectionImplementationResult) error {
	if err := inspectionLine(w, "interface %s\n", r.Interface); err != nil {
		return err
	}
	for _, item := range r.Types {
		if err := renderImplementation(w, item); err != nil {
			return err
		}
	}
	if err := renderReferences(w, "  other", r.OtherUses); err != nil {
		return err
	}
	return renderCalls(w, "  unresolved", r.Unresolved)
}

func renderImplementation(w io.Writer, item code.InspectionImplementation) error {
	if err := inspectionLine(w, "  type %s typeArguments=%s value=%s pointer=%s uses=%s\n", item.Declaration, item.TypeArguments, item.Value, item.Pointer, len(item.Uses)); err != nil {
		return err
	}
	for _, m := range item.Methods {
		if err := inspectionLine(w, "    method %s %s\n", m.Name, m.Declaration); err != nil {
			return err
		}
	}
	return renderReferences(w, "    use", item.Uses)
}

func renderReferences(w io.Writer, label string, references []code.InspectionReference) error {
	for _, ref := range references {
		if err := inspectionLine(w, label+" %s %s %s from=%s\n", ref.Package, ref.Site, ref.Use, ref.From); err != nil {
			return err
		}
	}
	return nil
}

func renderSemanticHeader(w io.Writer, query, version string, scope code.InspectionScope, gaps []string) error {
	if err := inspectionLine(w, "query %s version=%s\n", query, version); err != nil {
		return err
	}
	return renderInspectionHeader(w, scope, gaps)
}
