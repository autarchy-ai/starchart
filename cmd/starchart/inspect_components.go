package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"

	"github.com/autarchy-ai/starchart/internal/code"
	"github.com/autarchy-ai/starchart/internal/model"
)

// runInspectComponents measures the production build with the default model.
// Model findings use the format of the ordinary check.
func runInspectComponents(ctx context.Context, opts inspectOptions, fsys fs.FS, dir string, stdout, stderr io.Writer) int {
	if opts.selectMove != (code.MoveSelection{}) {
		return runSelectMove(ctx, opts, dir, stdout, stderr)
	}
	m, findings, err := validatedModel(fsys, defaultModel)
	if err != nil {
		if _, ok := errors.AsType[*fs.PathError](err); ok {
			return inspectFailure(stderr, "cannot read "+defaultModel)
		}
		return inspectFailure(stderr, "cannot parse "+defaultModel)
	}
	if len(findings) > 0 {
		writeFindings(stderr, findings)
		return 1
	}
	if opts.base != "" {
		return runComponentComparison(ctx, dir, m, opts, stdout, stderr)
	}
	render, err := componentRenderer(ctx, dir, m, opts)
	if err != nil {
		return inspectFailure(stderr, inspectionDiagnostic(err))
	}
	return writeInspection(ctx, render, stdout, stderr)
}

func componentRenderer(ctx context.Context, dir string, m *model.Model, opts inspectOptions) (func(io.Writer) error, error) {
	if opts.breaks {
		selection := code.BreakSelection{Component: &opts.component}
		if opts.edgeFrom != "" {
			selection = code.BreakSelection{From: &opts.edgeFrom, To: &opts.edgeTo}
		}
		r, err := code.BreakComponents(ctx, dir, m, selection)
		return func(w io.Writer) error { return renderBreaks(w, r, opts.json) }, err
	}
	if opts.propose != "" {
		r, err := code.ProposeMoves(ctx, dir, m, opts.propose)
		return func(w io.Writer) error { return renderMoves(w, r, opts.json) }, err
	}
	if opts.trying() {
		r, err := tryComponents(ctx, dir, m, opts)
		return func(w io.Writer) error { return renderTrial(w, r, opts.json) }, err
	}
	if opts.edgeFrom != "" {
		r, err := code.ExplainComponentEdge(ctx, dir, m, opts.edgeFrom, opts.edgeTo)
		return func(w io.Writer) error { return renderExplanation(w, r, opts.json) }, err
	}
	r, err := code.InspectComponents(ctx, dir, m, opts.component)
	return func(w io.Writer) error { return renderComponents(w, r, opts.json) }, err
}

func renderComponents(w io.Writer, r code.ComponentInspection, jsonOutput bool) error {
	if jsonOutput {
		return json.NewEncoder(w).Encode(r)
	}
	if err := renderSemanticHeader(w, r.Query, r.Version, r.Scope, r.Gaps); err != nil {
		return err
	}
	if err := inspectionLine(w, "testSupport %s\ncomponentFilter %s\n", r.TestSupport, r.Component); err != nil {
		return err
	}
	for _, a := range r.Assignments {
		if err := inspectionLine(w, "assignment %s %s\n", a.Package, a.Component); err != nil {
			return err
		}
	}
	for _, c := range r.Components {
		if err := renderComponentMeasures(w, c); err != nil {
			return err
		}
	}
	if err := renderComponentEdges(w, "edge", r.Edges); err != nil {
		return err
	}
	if err := renderComponentEdges(w, "internal", r.Internal); err != nil {
		return err
	}
	for _, c := range r.Cycles {
		if err := renderComponentCycle(w, "cycle", c); err != nil {
			return err
		}
	}
	return nil
}

func renderComponentMeasures(w io.Writer, c code.ComponentCoupling) error {
	if err := inspectionLine(w, "component %s incoming=%s outgoing=%s outgoingRatio=%s incomingFrom=%s outgoingTo=%s\n",
		c.ID, c.Incoming, c.Outgoing, c.OutgoingRatio, c.IncomingFrom, c.OutgoingTo); err != nil {
		return err
	}
	for _, group := range c.Groups {
		if err := inspectionLine(w, "group %s %s\n", c.ID, group); err != nil {
			return err
		}
	}
	return nil
}

// renderComponentCycle puts a fixed label before the members.
func renderComponentCycle(w io.Writer, label string, c code.ComponentCycle) error {
	if err := inspectionLine(w, label+" %s\n", c.Members); err != nil {
		return err
	}
	return renderComponentEdges(w, "path", c.Path)
}

func renderComponentEdges(w io.Writer, label string, edges []code.ComponentEdge) error {
	for _, e := range edges {
		if err := renderComponentEdge(w, label, e); err != nil {
			return err
		}
	}
	return nil
}

// renderComponentEdge puts a fixed label before the two component IDs.
func renderComponentEdge(w io.Writer, label string, e code.ComponentEdge) error {
	if err := inspectionLine(w, label+" %s %s\n", e.From, e.To); err != nil {
		return err
	}
	for _, imp := range e.Imports {
		if err := renderComponentImport(w, "  import", imp); err != nil {
			return err
		}
	}
	return nil
}

func renderComponentImport(w io.Writer, label string, imp code.ComponentImport) error {
	if err := inspectionLine(w, label+" %s %s\n", imp.From, imp.To); err != nil {
		return err
	}
	return renderSites(w, "    site", imp.Sites)
}

// renderSites puts a fixed label before each site.
func renderSites(w io.Writer, label string, sites []code.InspectionSite) error {
	for _, s := range sites {
		if err := inspectionLine(w, label+" %s:%s:%s\n", s.File, s.Line, s.Column); err != nil {
			return err
		}
	}
	return nil
}
