package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/autarchy-ai/starchart/internal/code"
	"github.com/autarchy-ai/starchart/internal/model"
)

// baseReport names the input of -base in messages.
const baseReport = "base report"

// inspectInput is a caller's file with its fixed name in messages and its size limit in bytes.
type inspectInput struct {
	label, name string
	limit       int
}

// readInspectInputs opens only the named regular files below the module root.
func readInspectInputs(ctx context.Context, dir string, inputs ...inspectInput) ([][]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, code.ComparisonError("cannot read " + inputs[0].label)
	}
	defer func() { _ = root.Close() }()
	contents := make([][]byte, 0, len(inputs))
	for _, input := range inputs {
		// Each input has its own limit, so a large first input does not make the next limit smaller.
		reader := systemReader{root: root}
		data, err := reader.read(ctx, input.name, input.limit)
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case inputRule(err, "") == model.RuleResourceLimit:
			return nil, code.ComparisonError(fmt.Sprintf("%s exceeds %d MiB", input.label, input.limit>>20))
		case err != nil:
			return nil, code.ComparisonError("cannot read " + input.label)
		}
		contents = append(contents, data)
	}
	return contents, nil
}

// runComponentComparison writes the complete report before it applies the rule for new cycles.
func runComponentComparison(ctx context.Context, dir string, m *model.Model, opts inspectOptions, stdout, stderr io.Writer) int {
	base, err := readInspectInputs(ctx, dir, inspectInput{baseReport, opts.base, model.ReportLimit})
	if err != nil {
		return inspectFailure(stderr, inspectionDiagnostic(err))
	}
	r, err := code.CompareComponents(ctx, dir, m, base[0])
	if err != nil {
		return inspectFailure(stderr, inspectionDiagnostic(err))
	}
	return writeComparison(ctx, r, opts, stdout, stderr)
}

func writeComparison(ctx context.Context, r code.ComponentComparison, opts inspectOptions, stdout, stderr io.Writer) int {
	status := writeInspection(ctx, func(w io.Writer) error { return renderComparison(w, r, opts.json) }, stdout, stderr)
	if status == 0 && opts.rejectCycles && r.Regressed() {
		return inspectFailure(stderr, "component cycles are new or expanded")
	}
	return status
}

func renderComparison(w io.Writer, r code.ComponentComparison, jsonOutput bool) error {
	if jsonOutput {
		return json.NewEncoder(w).Encode(r)
	}
	if err := renderComparisonHeader(w, r.Query, r.Version, r.Scope, r.Gaps, r.TestSupport); err != nil {
		return err
	}
	return renderComparisonChanges(w, r)
}

func renderComparisonChanges(w io.Writer, r code.ComponentComparison) error {
	if err := renderPackageChanges(w, r.Packages); err != nil {
		return err
	}
	if err := renderImportChanges(w, "", r.Imports); err != nil {
		return err
	}
	for _, e := range r.Edges.Added {
		if err := renderExplainedEdge(w, "edge added", e); err != nil {
			return err
		}
	}
	if err := renderComponentEdges(w, "edge removed", r.Edges.Removed); err != nil {
		return err
	}
	if err := renderCycleChanges(w, r.Cycles); err != nil {
		return err
	}
	for _, c := range r.Components {
		if err := inspectionLine(w, "component %s base=%s current=%s trend=%s ownershipChanged=%s incomingAdded=%s incomingRemoved=%s outgoingAdded=%s outgoingRemoved=%s groupsAdded=%s groupsRemoved=%s\n",
			c.ID, c.Base, c.Current, c.Trend, c.OwnershipChanged, c.Incoming.Added, c.Incoming.Removed, c.Outgoing.Added, c.Outgoing.Removed, c.Groups.Added, c.Groups.Removed); err != nil {
			return err
		}
	}
	return nil
}

func renderComparisonHeader(w io.Writer, query, version string, scope code.InspectionScope, gaps, testSupport []string) error {
	if err := renderSemanticHeader(w, query, version, scope, gaps); err != nil {
		return err
	}
	return inspectionLine(w, "testSupport %s\n", testSupport)
}

func renderPackageChanges(w io.Writer, p code.PackageChanges) error {
	for _, a := range p.Added {
		if err := inspectionLine(w, "package added %s %s\n", a.Package, a.Component); err != nil {
			return err
		}
	}
	for _, a := range p.Removed {
		if err := inspectionLine(w, "package removed %s %s\n", a.Package, a.Component); err != nil {
			return err
		}
	}
	for _, a := range p.Reassigned {
		if err := inspectionLine(w, "package reassigned %s from=%s to=%s\n", a.Package, a.From, a.To); err != nil {
			return err
		}
	}
	return nil
}

func renderImportChanges(w io.Writer, indent string, changes code.ImportChanges) error {
	for _, imp := range changes.Added {
		if err := renderComponentImport(w, indent+"import added", imp); err != nil {
			return err
		}
	}
	for _, imp := range changes.Removed {
		if err := renderComponentImport(w, indent+"import removed", imp); err != nil {
			return err
		}
	}
	for _, c := range changes.Changed {
		if err := renderSiteChange(w, indent, c); err != nil {
			return err
		}
	}
	return nil
}

func renderSiteChange(w io.Writer, indent string, c code.SiteChange) error {
	if err := inspectionLine(w, indent+"import changed %s %s base=%s current=%s\n", c.From, c.To, c.Base, c.Current); err != nil {
		return err
	}
	if err := renderSites(w, "    site added", c.Added); err != nil {
		return err
	}
	return renderSites(w, "    site removed", c.Removed)
}

func renderCycleChanges(w io.Writer, changes []code.CycleChange) error {
	for _, c := range changes {
		if err := inspectionLine(w, "cycleChange %s cause=%s\n", c.Change, c.Cause); err != nil {
			return err
		}
		for _, base := range c.Base {
			if err := renderComponentCycle(w, "baseCycle", base); err != nil {
				return err
			}
		}
		if c.Current == nil {
			continue
		}
		if err := renderComponentCycle(w, "currentCycle", *c.Current); err != nil {
			return err
		}
	}
	return nil
}

func renderExplainedEdge(w io.Writer, label string, e code.ExplainedEdge) error {
	if err := renderComponentEdge(w, label, e.Edge); err != nil {
		return err
	}
	if err := inspectionLine(w, "returnPath found=%s\n", len(e.ReturnPath) > 0); err != nil {
		return err
	}
	return renderComponentEdges(w, "return", e.ReturnPath)
}

func renderExplanation(w io.Writer, r code.ComponentExplanation, jsonOutput bool) error {
	if jsonOutput {
		return json.NewEncoder(w).Encode(r)
	}
	if err := renderComparisonHeader(w, r.Query, r.Version, r.Scope, r.Gaps, r.TestSupport); err != nil {
		return err
	}
	return renderExplainedEdge(w, "edge", code.ExplainedEdge{Edge: r.Edge, ReturnPath: r.ReturnPath})
}
